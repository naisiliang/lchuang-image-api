package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRC4LiveNativeTierContract(t *testing.T) {
	for _, tc := range []struct {
		name, ratio, size, resize string
		w,h int
		bad bool
	}{
		{"G01 oversized landscape","16:9","1536x864","pad",1672,941,false},
		{"G02 oversized square","1:1","1024x1024","pad",1254,1254,false},
		{"strict native","1:1","1024x1024","native",1254,1254,true},
		{"wrong aspect","1:1","1024x1024","pad",1672,1254,true},
		{"too small","1:1","1024x1024","pad",1000,1000,true},
		{"four K not disguised","16:9","3840x2160","pad",1920,1080,true},
	}{
		t.Run(tc.name,func(t *testing.T){
			p:=RequestPlan{Protocol:"openai",NativeSize:tc.size,Ratio:tc.ratio}
			if (nativeMismatch(Spec{Resolution:"1K",Resize:tc.resize},p,tc.w,tc.h)!="")!=tc.bad {t.Fatal(tc)}
		})
	}
}

func TestRC4OversizedDeliveryAndAudit(t *testing.T) {
	server,count:=mockImages(t,1254,1254)
	root,b,c,r:=rootFixture(t,server.URL+"/v1")
	for _,size:=range []string{"","1024x1024"} {
		dir,m,e:=createJob(root,filepath.Join(root,"out"),b,c,r,[]Spec{{Prompt:"product",Resolution:"1K",Ratio:"1:1",Size:size}})
		if e!=nil {t.Fatal(e)}
		rep,e:=runJobPolicy(root,dir,b,c,r,false,false,true)
		if e!=nil || rep.Completed!=1 || len(rep.Tasks[0].State.Artifacts)!=1 {t.Fatal(rep,e)}
		a:=rep.Tasks[0].State.Artifacts[0]
		want:=1254
		if size!="" {want=1024}
		if a.Width!=want || a.Height!=want || a.NativeWidth!=1254 || a.NativeHeight!=1254 || a.Transformed!=(size!="") || !strings.Contains(strings.Join(a.Warnings," "), "native tier minimum") {t.Fatal(a)}
		s,e:=readState(dir,m.Tasks[0].ID)
		if e!=nil || effectiveState(dir,m.Tasks[0],s).Status!="completed" {t.Fatal(s,e)}
		if e=execute([]string{"audit","--job",dir,"--skill-dir",root});e!=nil {t.Fatal(e)}
	}
	if count.Load()!=2 {t.Fatal("unexpected POSTs",count.Load())}
}

func TestRC4ResumeRetryPolicy(t *testing.T) {
	for _,tc:=range []struct{name string;limit int;legacy,archive,unknown bool;want int32}{
		{"fresh_pending_retries",3,false,false,false,3},
		{"no_retry_persisted",1,false,false,false,1},
		{"legacy_no_unrecorded_retry",3,true,false,false,1},
		{"prior_archive_blocks",3,false,true,false,0},
		{"prior_unknown_blocks",3,false,false,true,0},
	}{
		t.Run(tc.name,func(t *testing.T){
			var posts atomic.Int32
			raw:=rc3Raw(t)
			srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
				n:=posts.Add(1)
				w.Header().Set("X-Request-ID",fmt.Sprintf("resume-%d",n))
				if n<3 {w.WriteHeader(503);return}
				_,_=w.Write(raw)
			}))
			defer srv.Close()
			root,b,c,r:=rootFixture(t,srv.URL+"/v1")
			dir,m,e:=createJob(root,filepath.Join(root,"out"),b,c,r,[]Spec{{Prompt:"resume pending"}},tc.limit)
			if e!=nil {t.Fatal(e)}
			if tc.legacy {m.MaxAttempts=0;if e=writeJSON(filepath.Join(dir,"manifest.json"),m);e!=nil {t.Fatal(e)}}
			id:=m.Tasks[0].ID
			if tc.archive {
				if e=os.MkdirAll(attemptsDir(dir,id),0700);e!=nil {t.Fatal(e)}
			}
			if tc.unknown {
				if e=putState(dir,id,State{Status:"unknown",Error:"historic unknown"});e!=nil {t.Fatal(e)}
			}
			e=execute([]string{"resume","--job",dir,"--skill-dir",root})
			if posts.Load()!=tc.want || (e==nil)!=(tc.want==3) {t.Fatal(e,posts.Load())}
			_=execute([]string{"resume","--job",dir,"--skill-dir",root})
			if posts.Load()!=tc.want {t.Fatal("second resume replayed earlier attempt",posts.Load())}
		})
	}
}

func TestRC4ResumeAfterPriorUnknown(t *testing.T) {
	var posts atomic.Int32
	raw:=rc3Raw(t)
	srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		n:=posts.Add(1)
		if n==1 {w.WriteHeader(503);return}
		_,_=w.Write(raw)
	}))
	defer srv.Close()
	root,b,c,r:=rootFixture(t,srv.URL+"/v1")
	dir,m,e:=createJob(root,filepath.Join(root,"out"),b,c,r,[]Spec{{Prompt:"historic"},{Prompt:"never sent"}},3)
	if e!=nil {t.Fatal(e)}
	if e=putState(dir,m.Tasks[0].ID,State{Status:"unknown",Error:"old outcome unknown"});e!=nil {t.Fatal(e)}
	_=execute([]string{"resume","--continue-pending","--job",dir,"--skill-dir",root})
	rep,e:=reportJob(dir,m)
	if e!=nil || posts.Load()!=2 || rep.Unknown!=1 || rep.Completed!=1 || len(rep.Tasks[1].Attempts)!=2 {t.Fatal(rep,e,posts.Load())}
}

func TestRC4ResumeTimeoutBeforeHeaders(t *testing.T) {
	var posts atomic.Int32
	raw:=rc3Raw(t)
	srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		n:=posts.Add(1)
		if n==1 {
			time.Sleep(1500*time.Millisecond)
			return
		}
		_,_=w.Write(raw)
	}))
	defer srv.Close()
	root,b,c,r:=rootFixture(t,srv.URL+"/v1")
	c.Defaults.Timeout=1
	if e:=writeJSON(filepath.Join(root,"config.local.json"),c);e!=nil {t.Fatal(e)}
	dir,m,e:=createJob(root,filepath.Join(root,"out"),b,c,r,[]Spec{{Prompt:"resume timeout"}},3)
	if e!=nil {t.Fatal(e)}
	if e=execute([]string{"resume","--job",dir,"--skill-dir",root});e!=nil {t.Fatal(e)}
	rep,e:=reportJob(dir,m)
	if e!=nil || posts.Load()!=2 || rep.Completed!=1 || len(rep.Tasks[0].Attempts)!=2 || rep.Tasks[0].Attempts[0].ErrorCode!="request_timeout" {t.Fatal(rep,e,posts.Load())}
}
