package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxGenerationAttempts = 3

// Attempts are separate, immutable records, never overwritten to hide failures.
// This policy covers the first execution of never-sent tasks in run, batch
// and resume when the job records a three-attempt policy. Prior attempts
// interrupted across process boundaries are never automatically replayed.
type AttemptSummary struct {
	Number int `json:"number"`
	Status string `json:"status"`
	HTTPStatus int `json:"http_status,omitempty"`
	RequestID string `json:"request_id,omitempty"`
	Error string `json:"error,omitempty"`
	ErrorCode string `json:"error_code,omitempty"`
	OutcomeUnknown bool `json:"outcome_unknown,omitempty"`
}

func attemptsDir(dir, id string) string { return filepath.Join(dir, ".attempts", id) }

// A crash after archiving an attempt can leave a new pending state. The mere
// existence of an attempt archive (even unreadable) must block a later resume.
func hasAttemptArchive(dir, id string) bool {
	_, err := os.Lstat(attemptsDir(dir, id))
	return !os.IsNotExist(err)
}
func attemptHistory(dir, id string, current State) ([]AttemptSummary, error) {
	var a []AttemptSummary
	add := func(s State) {
		v := AttemptSummary{Number:len(a)+1, Status:s.Status, HTTPStatus:s.HTTPStatus, RequestID:s.RequestID, Error:s.Error, OutcomeUnknown:s.Status=="unknown" || s.Status=="in_flight"}
		if s.Response != nil { v.ErrorCode=s.Response.ErrorCode }
		a=append(a,v)
	}
	for i:=1; i<maxGenerationAttempts; i++ {
		name:=fmt.Sprintf("%02d",i)
		_, e:=os.Lstat(filepath.Join(attemptsDir(dir,id),name))
		if os.IsNotExist(e) { break }
		if e!=nil { return nil,errors.New("cannot inspect attempt history") }
		s,e:=readState(attemptsDir(dir,id),name)
		if e!=nil { return nil,errors.New("cannot read previous attempt evidence") }
		add(s)
	}
	if current.Status!="pending" || current.Response!=nil { add(current) }
	return a,nil
}

// Do not repeat permanent configuration errors, local storage errors, safety
// rejections, unsupported conversions or a response that produced a usable image.
func retryableGeneration(dir,id string,s State) bool {
	if s.Response==nil || len(s.Artifacts)!=0 { return false }
	if s.Status=="http_error" {
		code:=s.HTTPStatus
		return code==408 || code==409 || code==425 || code==429 || (code>=500 && code<=599 && code!=501 && code!=505)
	}
	if s.Status=="unknown" && !s.Response.BodyComplete {
		switch s.Response.ErrorCode {
		case "request_timeout","request_interrupted","request_unexpected_eof","body_timeout","body_interrupted","body_unexpected_eof","body_length_mismatch","body_no_progress","body_empty":
			return true
		}
	}
	if s.Status!="needs_review" || !s.Response.BodyComplete { return false }
	switch s.Error {
	case "response is not valid JSON","invalid base64 image","unsupported or corrupt raster (PNG/JPEG/static WebP only)","full image decoding failed":
		return true
	case "gateway returned no final raster image (possibly blocked, unsupported protocol or asynchronous result)":
		raw,e:=readLimited(rawPath(dir,id),maxResponse)
		if e!=nil { return false }
		var obj map[string]any
		if json.Unmarshal(raw,&obj)!=nil { return false }
		// A normal synchronous response that contains no image can retry.
		// Do not retry explicit provider refusals, blocked prompts, or async jobs.
		if obj["error"]!=nil || obj["promptFeedback"]!=nil || obj["prompt_feedback"]!=nil { return false }
		status,_:=obj["status"].(string)
		if status!="" && status!="completed" { return false }
		if items,ok:=obj["data"].([]any); ok && len(items)==0 { return true }
		if items,ok:=obj["candidates"].([]any); ok {
			for _,v:=range items {
				m,ok:=v.(map[string]any)
				if !ok || m["finishReason"]!="STOP" { return false }
			}
			return true
		}
		if items,ok:=obj["output"].([]any); ok && status=="completed" {
			for _,v:=range items {
				m,ok:=v.(map[string]any)
				if !ok || m["type"]!="message" { return false }
				parts,ok:=m["content"].([]any)
				if !ok { return false }
				for _,part:=range parts {
					p,ok:=part.(map[string]any)
					if !ok || p["type"]!="output_text" { return false }
				}
			}
			return true
		}
	}
	return false
}

func generationRetryDelay(s State, attempt int) (time.Duration,error) {
	wait:=time.Duration(attempt)*time.Second
	if s.RetryAfter!="" {
		var requested time.Duration
		if n,e:=strconv.ParseInt(s.RetryAfter,10,32); e==nil { requested=time.Duration(n)*time.Second
		} else if t,e:=http.ParseTime(s.RetryAfter); e==nil { requested=time.Until(t) }
		if requested>2*time.Minute { return 0,errors.New("gateway requested a retry delay above 120 seconds; try again later") }
		if requested>wait { wait=requested }
	}
	return wait,nil
}

func archiveFailedAttempt(dir,id string,number int) error {
	if number<1 || number>=maxGenerationAttempts { return errors.New("generation attempt limit reached") }
	dst:=filepath.Join(attemptsDir(dir,id),fmt.Sprintf("%02d",number))
	if e:=os.MkdirAll(attemptsDir(dir,id),0700); e!=nil { return errors.New("cannot create attempt evidence directory") }
	if _,e:=os.Lstat(dst); !os.IsNotExist(e) { return errors.New("attempt evidence already exists; no overwrite") }
	if e:=os.Rename(filepath.Join(dir,id),dst); e!=nil { return errors.New("cannot preserve failed attempt; stopped before resending") }
	// If interrupted between rename and journaling, the current task lacks a
	// pending state. Existing resume fails closed; evidence remains in dst.
	if e:=os.Mkdir(filepath.Join(dir,id),0700); e!=nil { return errors.New("cannot create next attempt directory; previous evidence retained") }
	if e:=putState(dir,id,State{Status:"pending"}); e!=nil { return errors.New("cannot journal next attempt; previous evidence retained") }
	return nil
}

func freshRetryPlan(root,dir string,t Task) (RequestPlan,LocalConfig,error) {
	var p RequestPlan
	var c LocalConfig
	spec,e:=taskSpec(dir,t)
	if e!=nil { return p,c,e }
	b,e:=loadBinding(root)
	if e!=nil { return p,c,e }
	c,e=loadLocal(root)
	if e!=nil { return p,c,e }
	r,e:=loadRegistry(root)
	if e!=nil { return p,c,e }
	p,e=makePlan(root,b,c,r,spec,true)
	if e!=nil { return p,c,e }
	if t.Plan.Fingerprint=="" || !planMatches(p,t.Plan) { return p,c,errors.New("approved request plan changed; retry cancelled") }
	return p,c,checkJobBudget(dir,int64(maxResponse+(1<<20)))
}

func executeFreshTask(root,dir string,t Task,p RequestPlan,c LocalConfig) error {
	initial,e:=readState(dir,t.ID)
	if e!=nil { return e }
	history,e:=attemptHistory(dir,t.ID,initial)
	if e!=nil || len(history)!=0 || hasAttemptArchive(dir,t.ID) { return errors.New("automatic retry execution requires a never-sent task") }
	for attempt:=1; attempt<=maxGenerationAttempts; attempt++ {
		fmt.Fprintln(os.Stderr,"REQUEST",t.ID,p.Model,p.Protocol,"attempt",attempt,"of",maxGenerationAttempts)
		e=receive(dir,t.ID,p,c.Defaults.Timeout)
		if e==nil {
			s,readErr:=readState(dir,t.ID)
			if readErr!=nil { return readErr }
			_,e=recoverTask(dir,t,s,c)
		}
		if e==nil { return nil }
		s,readErr:=readState(dir,t.ID)
		if readErr!=nil { return errors.New("cannot read attempt state; no retry") }
		reason:=s.Error
		if reason=="" { reason=e.Error() }
		reason=strings.TrimSuffix(reason,"; no automatic resend")
		reason=strings.TrimSuffix(reason,"; no automatic retry")
		if s.Response != nil && s.Response.ErrorCode != "" && !strings.Contains(reason,s.Response.ErrorCode) {
			reason += " ("+s.Response.ErrorCode+")"
		}
		if !retryableGeneration(dir,t.ID,s) {
			return fmt.Errorf("%s: generation stopped after attempt %d: %s",t.ID,attempt,reason)
		}
		if attempt==maxGenerationAttempts {
			return fmt.Errorf("%s: generation failed after %d attempts (2 retries): %s",t.ID,attempt,reason)
		}
		wait,err:=generationRetryDelay(s,attempt)
		if err!=nil { return fmt.Errorf("%s: %s; %s",t.ID,reason,err) }
		fmt.Fprintf(os.Stderr,"RETRY %s after attempt %d: %s; waiting %s\n",t.ID,attempt,reason,wait)
		time.Sleep(wait)
		p,c,err=freshRetryPlan(root,dir,t)
		if err!=nil { return fmt.Errorf("%s: retry preflight failed: %w",t.ID,err) }
		if err=archiveFailedAttempt(dir,t.ID,attempt); err!=nil { return err }
	}
	return errors.New("generation attempt limit reached")
}
