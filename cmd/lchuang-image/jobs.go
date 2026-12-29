package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type BatchFile struct {
	Defaults     json.RawMessage   `json:"defaults,omitempty"`
	SharedImages []string          `json:"shared_images,omitempty"`
	Tasks        []json.RawMessage `json:"tasks"`
}
type Task struct {
	ID   string      `json:"id"`
	Spec Spec        `json:"spec"`
	Plan RequestPlan `json:"plan"`
}

const jobSchemaVersion = 1
const maxStoredJobsPerRoot = 100
const maxJobOutputBytes int64 = 2 << 30

type Manifest struct {
	SchemaVersion int    `json:"schema_version,omitempty"`
	Version       string `json:"version"`
	JobID         string `json:"job_id"`
	Created       string `json:"created"`
	MaxAttempts   int    `json:"max_attempts,omitempty"`
	Tasks         []Task `json:"tasks"`
}
type State struct {
	Status     string            `json:"status"`
	Updated    string            `json:"updated"`
	HTTPStatus int               `json:"http_status,omitempty"`
	RequestID  string            `json:"request_id,omitempty"`
	RawSHA256  string            `json:"raw_sha256,omitempty"`
	RetryAfter string            `json:"retry_after,omitempty"`
	Error      string            `json:"error,omitempty"`
	Artifacts  []Artifact        `json:"artifacts,omitempty"`
	Response   *ResponseEvidence `json:"response_evidence,omitempty"`
}
type JobReport struct {
	Job               string         `json:"job"`
	Total             int            `json:"total"`
	Completed         int            `json:"completed"`
	NeedsReview       int            `json:"needs_review"`
	NeedsVisualReview int            `json:"needs_visual_review"`
	StatusCounts      map[string]int `json:"status_counts"`
	Unknown           int            `json:"unknown"`
	Tasks             []TaskReport   `json:"tasks"`
	ContactSheet      string         `json:"contact_sheet,omitempty"`
}
type TaskReport struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Model    string `json:"model"`
	Protocol string `json:"protocol"`
	State    State  `json:"state"`
	Attempts []AttemptSummary `json:"attempts,omitempty"`
}

var safeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,49}$`)

func timeNow() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func randomID() string {
	var b [8]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic("system randomness unavailable")
	}
	return hex.EncodeToString(b[:])
}
func statePath(dir, id string) string { return filepath.Join(dir, id, "state.json") }
func rawPath(dir, id string) string   { return filepath.Join(dir, id, "response.json") }
func putState(dir, id string, s State) error {
	s.Updated = timeNow()
	return writeJSON(statePath(dir, id), s)
}
func readState(dir, id string) (State, error) {
	var s State
	b, e := readLimited(statePath(dir, id), maxConfig)
	if e != nil {
		return s, e
	}
	e = strictJSON(b, &s)
	return s, e
}
func lockJob(dir string) (func(), error) {
	p := filepath.Join(dir, ".job-lock")
	if e := os.Mkdir(p, 0700); e != nil {
		return nil, errors.New("job locked; do not start a second process; unlock manually only after original process has stopped")
	}
	_ = writeJSON(filepath.Join(p, "owner.json"), map[string]any{"pid": os.Getpid(), "created": timeNow()})
	return func() { _ = os.RemoveAll(p) }, nil
}
func checkDisk(dir string, need uint64) error {
	free, e := availableBytes(dir)
	if e != nil {
		return errors.New("cannot verify free space on output filesystem")
	}
	if free < need {
		return fmt.Errorf("not enough free space: need at least %d MiB before request", need>>20)
	}
	return nil
}

func countStoredJobs(root string) (int, error) {
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, errors.New("cannot inspect output job directory")
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, statErr := os.Lstat(filepath.Join(root, entry.Name(), "manifest.json"))
		if statErr == nil && info.Mode().IsRegular() {
			count++
		}
	}
	return count, nil
}

func lockOutputRoot(root string) (func(), error) {
	lock := filepath.Join(root, ".lchuang-create-lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return nil, errors.New("output root is locked; confirm no job creation is running before using unlock --output-root")
	}
	if err := writeJSON(filepath.Join(lock, "owner.json"), map[string]any{"pid": os.Getpid(), "created": timeNow()}); err != nil {
		_ = os.RemoveAll(lock)
		return nil, errors.New("cannot journal output root lock")
	}
	return func() { _ = os.RemoveAll(lock) }, nil
}

func unlockOutputRoot(root string) error {
	lock := filepath.Join(root, ".lchuang-create-lock")
	info, err := os.Lstat(lock)
	if err != nil || !info.IsDir() {
		return errors.New("output root creation lock not found")
	}
	return os.RemoveAll(lock)
}

func checkJobBudget(dir string, additional int64) error {
	if additional < 0 || additional > maxJobOutputBytes {
		return errors.New("job output budget exceeded")
	}
	var total int64
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			if info.Size() > maxJobOutputBytes-total {
				return errors.New("job output budget exceeded")
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil || total > maxJobOutputBytes-additional {
		return errors.New("job output budget reached; archive reviewed jobs manually before writing more data")
	}
	return nil
}

func checkJobFileBudget(dir, path string, additional int64) error {
	info, err := os.Lstat(path)
	if err == nil && info.Mode().IsRegular() {
		additional = 0
	} else if err != nil && !os.IsNotExist(err) {
		return errors.New("cannot inspect job output path")
	}
	return checkJobBudget(dir, additional)
}
func writeProbe(dir string) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return errors.New("output directory cannot be created")
	}
	f, e := os.CreateTemp(dir, ".write-test-")
	if e != nil {
		return errors.New("output directory is not writable")
	}
	n := f.Name()
	_, e = f.Write([]byte("test"))
	if e == nil {
		e = f.Sync()
	}
	f.Close()
	os.Remove(n)
	if e != nil {
		return errors.New("output write test failed")
	}
	return nil
}
func nonNullObject(raw []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	for _, v := range fields {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return false
		}
	}
	return true
}
func readBatch(path string) ([]Spec, error) {
	b, e := readLimited(path, 8<<20)
	if e != nil {
		return nil, e
	}
	var bf BatchFile
	if e = strictJSON(b, &bf); e != nil {
		return nil, errors.New("invalid batch JSON; see examples/batch.json")
	}
	if len(bf.Tasks) < 1 || len(bf.Tasks) > maxTasks {
		return nil, errors.New("batch must contain 1..100 tasks")
	}
	base, _ := filepath.Abs(filepath.Dir(path))
	abs := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(base, p)
	}
	out := []Spec{}
	var d Spec
	if len(bf.Defaults) > 0 {
		if !nonNullObject(bf.Defaults) || strictJSON(bf.Defaults, &d) != nil {
			return nil, errors.New("invalid batch defaults")
		}
	}
	for i, t := range bf.Tasks {
		// Decode onto defaults to preserve explicit false, empty strings and arrays.
		// Decode null is rejected: it must not silently mean inherit for scalar fields.
		if !nonNullObject(t) {
			return nil, fmt.Errorf("invalid batch task %d; omit fields to inherit, null is not allowed", i+1)
		}
		s := d
		s.Images = append([]string(nil), d.Images...)
		if strictJSON(t, &s) != nil {
			return nil, fmt.Errorf("invalid batch task %d", i+1)
		}
		s.Images = append(append([]string{}, bf.SharedImages...), s.Images...)
		for j, p := range s.Images {
			s.Images[j] = abs(p)
		}
		s.Mask = abs(s.Mask)
		if s.Name == "" {
			s.Name = fmt.Sprintf("panel-%02d", i+1)
		}
		out = append(out, s)
	}
	return out, nil
}
func snapshot(dir, p string) (string, error) {
	b, e := readLimited(p, maxInputImage)
	if e != nil {
		return "", errors.New("cannot read reference input")
	}
	im, e := inspectImage(b)
	if e != nil {
		return "", e
	}
	ext := im.Format
	if ext == "jpeg" {
		ext = "jpg"
	}
	rel := filepath.Join("inputs", digest(b)+"."+ext)
	dst := filepath.Join(dir, rel)
	if _, e = os.Stat(dst); os.IsNotExist(e) {
		if e = checkJobFileBudget(dir, dst, int64(len(b))); e != nil {
			return "", e
		}
		if e = writeAtomic(dst, b); e != nil {
			return "", e
		}
	} else if e != nil {
		return "", e
	}
	return dst, nil
}
func relativeInputs(dir string, s Spec) (Spec, error) {
	for i, p := range s.Images {
		rel, e := filepath.Rel(dir, p)
		if e != nil || !strings.HasPrefix(filepath.ToSlash(rel), "inputs/") {
			return s, errors.New("reference snapshot path invalid")
		}
		s.Images[i] = filepath.ToSlash(rel)
	}
	if s.Mask != "" {
		rel, e := filepath.Rel(dir, s.Mask)
		if e != nil || !strings.HasPrefix(filepath.ToSlash(rel), "inputs/") {
			return s, errors.New("mask snapshot path invalid")
		}
		s.Mask = filepath.ToSlash(rel)
	}
	return s, nil
}
func taskSpec(dir string, t Task) (Spec, error) {
	s := t.Spec
	s.Images = append([]string{}, s.Images...)
	resolve := func(p string) (string, error) {
		if !strings.HasPrefix(p, "inputs/") || strings.Contains(p, "..") || strings.Count(p, "/") != 1 || strings.Contains(p, "\\") {
			return "", errors.New("invalid snapshot path")
		}
		f := filepath.Join(dir, filepath.FromSlash(p))
		raw, e := readLimited(f, maxInputImage)
		if e != nil {
			return "", errors.New("reference snapshot missing")
		}
		if !strings.HasPrefix(filepath.Base(f), digest(raw)+".") {
			return "", errors.New("reference snapshot hash mismatch")
		}
		return f, nil
	}
	for i, p := range s.Images {
		q, e := resolve(p)
		if e != nil {
			return s, e
		}
		s.Images[i] = q
	}
	if s.Mask != "" {
		q, e := resolve(s.Mask)
		if e != nil {
			return s, e
		}
		s.Mask = q
	}
	return s, nil
}
func createJob(root, output string, b Binding, c LocalConfig, r Registry, specs []Spec, attemptLimit ...int) (string, Manifest, error) {
	var m Manifest
	limit := maxGenerationAttempts
	if len(attemptLimit) > 0 {
		limit = attemptLimit[0]
	}
	if limit != 1 && limit != maxGenerationAttempts {
		return "", m, errors.New("invalid generation attempt limit")
	}
	if len(specs) < 1 || len(specs) > maxTasks {
		return "", m, errors.New("job must contain 1..100 tasks")
	}
	if output == "" {
		output = c.Defaults.OutputDir
	}
	if output == "" {
		output = filepath.Join("outputs", "lchuang-images")
	}
	output, e := filepath.Abs(output)
	if e != nil {
		return "", m, e
	}
	if e = writeProbe(output); e != nil {
		return "", m, e
	}
	if e = checkDisk(output, uint64((256+16*len(specs))<<20)); e != nil {
		return "", m, e
	}
	unlockRoot, e := lockOutputRoot(output)
	if e != nil {
		return "", m, e
	}
	defer unlockRoot()
	stored, e := countStoredJobs(output)
	if e != nil {
		return "", m, e
	}
	if stored >= maxStoredJobsPerRoot {
		return "", m, fmt.Errorf("output root reached the %d-job retention limit; archive reviewed jobs manually", maxStoredJobsPerRoot)
	}
	id := time.Now().Format("20060102-150405") + "-" + randomID()
	dir := filepath.Join(output, id)
	if e = os.Mkdir(dir, 0700); e != nil {
		return "", m, e
	}
	m = Manifest{SchemaVersion: jobSchemaVersion, Version: version, JobID: id, Created: timeNow(), MaxAttempts: limit}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(dir)
		}
	}()
	for i, s := range specs {
		s = defaults(s, c)
		s.Images = append([]string{}, s.Images...)
		if s.Name == "" {
			s.Name = fmt.Sprintf("image-%02d", i+1)
		}
		if !safeName.MatchString(s.Name) {
			return "", m, errors.New("task names must contain only ASCII letters, digits, hyphen or underscore")
		}
		for j, p := range s.Images {
			q, e := snapshot(dir, p)
			if e != nil {
				return "", m, e
			}
			s.Images[j] = q
		}
		if s.Mask != "" {
			q, e := snapshot(dir, s.Mask)
			if e != nil {
				return "", m, e
			}
			s.Mask = q
		}
		p, e := makePlan(root, b, c, r, s, true)
		if e != nil {
			return "", m, fmt.Errorf("task %d preflight: %w", i+1, e)
		}
		s = p.Spec
		s.Protocol = p.Protocol
		s.Family = p.Family
		s, e = relativeInputs(dir, s)
		if e != nil {
			return "", m, e
		}
		p.Body = nil
		p.Spec = Spec{}
		p.Endpoint = Endpoint{}
		tid := fmt.Sprintf("%03d-%s", i+1, s.Name)
		m.Tasks = append(m.Tasks, Task{tid, s, p})
		if e = writeProbe(filepath.Join(dir, tid)); e != nil {
			return "", m, e
		}
		if e = putState(dir, tid, State{Status: "pending"}); e != nil {
			return "", m, e
		}
	}
	if e = writeJSON(filepath.Join(dir, "manifest.json"), m); e != nil {
		return "", m, e
	}
	complete = true
	return dir, m, nil
}
func loadJob(dir string) (Manifest, error) {
	var m Manifest
	b, e := readLimited(filepath.Join(dir, "manifest.json"), 16<<20)
	if e != nil {
		return m, e
	}
	if e = strictJSON(b, &m); e != nil {
		return m, errors.New("invalid job manifest")
	}
	if (m.SchemaVersion != jobSchemaVersion && !(m.SchemaVersion == 0 && m.Version == "3.0.0-rc.1")) || len(m.Tasks) < 1 || len(m.Tasks) > maxTasks {
		return m, errors.New("unsupported job schema or task count")
	}
	if m.MaxAttempts != 0 && m.MaxAttempts != 1 && m.MaxAttempts != maxGenerationAttempts {
		return m, errors.New("invalid job attempt limit")
	}
	for i, t := range m.Tasks {
		if !safeName.MatchString(t.Spec.Name) || t.ID != fmt.Sprintf("%03d-%s", i+1, t.Spec.Name) {
			return m, errors.New("invalid job task ID")
		}
	}
	return m, nil
}
func apiClient(timeout int) *http.Client {
	if timeout == 0 {
		timeout = 300
	}
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true, DisableCompression: true, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: time.Duration(timeout) * time.Second}
	return &http.Client{Timeout: time.Duration(timeout) * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,200}$`)

func receive(dir, id string, p RequestPlan, timeout int) error {
	if e := checkDisk(filepath.Join(dir, id), 256<<20); e != nil {
		return e
	}
	if e := writeProbe(filepath.Join(dir, id)); e != nil {
		return e
	}
	if _, e := os.Lstat(rawPath(dir, id)); !os.IsNotExist(e) || hasPartial(dir, id) {
		return errors.New("raw or partial response already exists; recover or reconcile instead of resending")
	}
	prior, e := readState(dir, id)
	if e != nil || prior.Status != "pending" || prior.Response != nil || prior.HTTPStatus != 0 || prior.RawSHA256 != "" || prior.RequestID != "" {
		return errors.New("task is not verifiably pending; no resend")
	}
	req, e := http.NewRequest("POST", p.URL, bytes.NewReader(p.Body))
	if e != nil {
		return errors.New("request construction failed")
	}
	req.Header.Set("Content-Type", p.ContentType)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "lchuang-image-api/"+version)
	if p.Endpoint.Header == "x-goog-api-key" {
		req.Header.Set("x-goog-api-key", p.Endpoint.Key)
	} else {
		req.Header.Set("Authorization", "Bearer "+p.Endpoint.Key)
	}
	if p.Protocol == "gemini-interactions" {
		req.Header.Set("Api-Revision", p.Endpoint.Revision)
	}
	start := time.Now()
	state := State{Status: "in_flight", Response: &ResponseEvidence{Started: start.UTC().Format(time.RFC3339Nano)}}
	if e = putState(dir, id, state); e != nil {
		return errors.New("cannot journal request before sending")
	}
	cl := apiClient(timeout)
	defer cl.CloseIdleConnections()
	res, e := cl.Do(req)
	if e != nil {
		return receiveFailure(dir, id, state, networkCode(e, "request"), "request failed before response headers", start)
	}
	defer res.Body.Close()
	headers := time.Now()
	state.HTTPStatus = res.StatusCode
	state.Response.HeadersAt = headers.UTC().Format(time.RFC3339Nano)
	state.Response.HeaderMS = headers.Sub(start).Milliseconds()
	if res.ContentLength >= 0 {
		n := res.ContentLength
		state.Response.DeclaredBytes = &n
	}
	rid := res.Header.Get("x-request-id")
	if safeRequestID.MatchString(rid) && !strings.Contains(rid, p.Endpoint.Key) {
		state.RequestID = rid
	}
	if v := strings.TrimSpace(res.Header.Get("Retry-After")); retryAfterValue(v) && !strings.Contains(v, p.Endpoint.Key) {
		state.RetryAfter = v
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		state.Status = "http_error"
		state.Error = httpHint(res.StatusCode)
		state.Response.ErrorCode = "http_status"
		state.Response.ReceiveMS = time.Since(start).Milliseconds()
		if e = putState(dir, id, state); e != nil {
			return errors.New("cannot journal HTTP error; no resend")
		}
		return errors.New(state.Error)
	}
	// Persist safe header metadata BEFORE reading any response bytes.
	if e = putState(dir, id, state); e != nil {
		return errors.New("cannot journal response headers; no resend")
	}
	if res.ContentLength > maxResponse {
		return receiveFailure(dir, id, state, "declared_response_too_large", "response declared above 128 MiB", start)
	}
	file, e := os.OpenFile(partialPath(dir, id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return receiveFailure(dir, id, state, "storage_open_failed", "response storage failed", start)
	}
	bodyStart := time.Now()
	hash, code := copyBoundedResponse(file, res.Body, maxResponse, state.Response)
	state.Response.BodyMS = time.Since(bodyStart).Milliseconds()
	state.Response.PartialSHA256 = hash
	state.Response.CopyErrorCode = code
	syncStart := time.Now()
	syncErr := file.Sync()
	closeErr := file.Close()
	state.Response.SyncCloseMS = time.Since(syncStart).Milliseconds()
	if syncErr != nil {
		return receiveFailure(dir, id, state, "storage_sync_failed", "response sync failed", start)
	}
	if closeErr != nil {
		return receiveFailure(dir, id, state, "storage_close_failed", "response close failed", start)
	}
	if code != "" {
		return receiveFailure(dir, id, state, code, "response not complete ("+code+")", start)
	}
	if res.ContentLength >= 0 && state.Response.ReadBytes != res.ContentLength {
		return receiveFailure(dir, id, state, "body_length_mismatch", "response length mismatch", start)
	}
	if state.Response.StoredBytes == 0 {
		return receiveFailure(dir, id, state, "body_empty", "empty response", start)
	}
	// Journal completeness before rename so a crash between the two is recoverable.
	state.RawSHA256 = hash
	state.Response.BodyComplete = true
	state.Response.ReceiveMS = time.Since(start).Milliseconds()
	if e = putState(dir, id, state); e != nil {
		return errors.New("cannot journal complete response; no resend")
	}
	commitStart := time.Now()
	if e = promotePartial(dir, id, state); e != nil {
		state.Response.CommitMS = time.Since(commitStart).Milliseconds()
		return receiveFailure(dir, id, state, "storage_commit_failed", "cannot commit response to disk", start)
	}
	state.Status = "received"
	state.Response.CommitMS = time.Since(commitStart).Milliseconds()
	state.Response.ReceiveMS = time.Since(start).Milliseconds()
	return putState(dir, id, state)
}
func retryAfterValue(v string) bool {
	if len(v) > 64 {
		return false
	}
	if n, e := strconv.ParseUint(v, 10, 32); e == nil && n <= 604800 {
		return true
	}
	_, e := http.ParseTime(v)
	return e == nil
}
func httpHint(code int) string {
	msg := map[int]string{400: "verify model capability, protocol and parameters", 401: "verify configured API key", 402: "verify gateway balance", 403: "verify model/channel permission", 404: "verify exact model mapping and route", 413: "reduce reference image size", 429: "rate limited; stop batch and inspect Retry-After", 500: "gateway error; inspect gateway request records", 502: "gateway upstream error", 503: "gateway unavailable"}[code]
	if msg == "" {
		msg = "inspect gateway status"
	}
	return fmt.Sprintf("HTTP %d: %s; no automatic resend", code, msg)
}
func saveNoOverwriteOrSame(path string, b []byte) error {
	if old, e := readLimited(path, maxOutputImage); e == nil {
		if digest(old) == digest(b) {
			return nil
		}
		return errors.New("existing output differs; refusing overwrite")
	} else if !os.IsNotExist(e) {
		return errors.New("cannot inspect existing output")
	}
	// Write a complete temp file first and publish with a no-replace hard link.
	f, e := os.CreateTemp(filepath.Dir(path), ".image-part-")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Link(tmp, path); e == nil {
		return nil
	}
	if old, e := readLimited(path, maxOutputImage); e == nil {
		if digest(old) == digest(b) {
			return nil
		}
		return errors.New("existing output differs; refusing overwrite")
	}
	// Filesystems without hard links: exclusively create, never replace.
	f, e = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		_ = os.Remove(path)
	}
	return e
}
func recoverTask(dir string, t Task, s State, c LocalConfig) (State, error) {
	processingStart := time.Now()
	// rc.3 never creates response.json without a completion marker. Legacy
	// rc.1/rc.2 states have no response_evidence and retain their recovery path.
	if s.Response != nil && !s.Response.BodyComplete {
		if _, e := os.Lstat(rawPath(dir, t.ID)); e == nil {
			s.Status = "integrity_failed"
			s.Error = "response has no verified transport completion marker; no resend"
			if e = putState(dir, t.ID, s); e != nil {
				return s, e
			}
			return s, errors.New(s.Error)
		}
	}
	if _, e := os.Stat(rawPath(dir, t.ID)); os.IsNotExist(e) && verifiedPartial(dir, t.ID, s) {
		if e = promotePartial(dir, t.ID, s); e != nil {
			return s, e
		}
	}
	raw, e := readLimited(rawPath(dir, t.ID), maxResponse)
	if e != nil {
		return s, errors.New("complete raw response not available")
	}
	if s.RawSHA256 != "" && digest(raw) != s.RawSHA256 {
		s.Status = "integrity_failed"
		s.Error = "saved response hash mismatch; refusing recovery"
		_ = putState(dir, t.ID, s)
		return s, errors.New(s.Error)
	}
	// Legacy responses have no recorded hash; establish one now without claiming historical integrity.
	s.RawSHA256 = digest(raw)
	sources, e := imageSources(raw, t.Plan.Protocol)
	if e != nil {
		s.Status = "needs_review"
		s.Error = e.Error()
		if s.Response != nil {
			s.Response.ProcessingMS = time.Since(processingStart).Milliseconds()
		}
		_ = putState(dir, t.ID, s)
		return s, e
	}
	previous := s.Artifacts
	s.Artifacts = nil
	s.Status = "completed"
	s.Error = ""
	for i, src := range sources {
		nativeBase := filepath.Join(dir, t.ID, fmt.Sprintf("native-%02d", i+1))
		var data []byte
		// For inline images the original response is authoritative, not mutable native files.
		// Reuse a cached URL image only if a previous recovery recorded its hash.
		if src.Encoded == "" && i < len(previous) && previous[i].NativeSHA256 != "" {
			for _, ext := range []string{"png", "jpg", "webp"} {
				if d, err := readLimited(nativeBase+"."+ext, maxOutputImage); err == nil && digest(d) == previous[i].NativeSHA256 {
					data = d
					break
				}
			}
		}
		if data == nil {
			data, e = sourceBytes(src, c.Security.AllowURLResponse)
		} else {
			e = nil
		}
		if e != nil {
			s.Status = "needs_review"
			s.Error = e.Error()
			break
		}
		in, decoded, e := decodeVerified(data)
		if e != nil {
			s.Status = "needs_review"
			s.Error = e.Error()
			break
		}
		ext := in.Format
		if ext == "jpeg" {
			ext = "jpg"
		}
		nativePath := nativeBase + "." + ext
		if e = checkJobFileBudget(dir, nativePath, int64(len(data))); e != nil {
			s.Status = "needs_review"
			s.Error = e.Error()
			break
		}
		if e = saveNoOverwriteOrSame(nativePath, data); e != nil {
			s.Status = "needs_review"
			s.Error = "native image storage failed"
			break
		}
		out, a, e := processVerifiedImage(in, decoded, t.Spec, t.Plan)
		if e != nil {
			s.Status = "needs_review"
			s.Error = e.Error()
			a = Artifact{File: filepath.ToSlash(filepath.Join(t.ID, fmt.Sprintf("native-%02d.%s", i+1, ext))), Format: in.Format, Width: in.Width, Height: in.Height, NativeWidth: in.Width, NativeHeight: in.Height, SHA256: digest(data), NativeSHA256: digest(data), Bytes: len(data), Warnings: []string{"Original retained; requested final processing not completed."}}
			s.Artifacts = append(s.Artifacts, a)
			continue
		}
		name := imageName(i+1, a.Format)
		finalPath := filepath.Join(dir, t.ID, name)
		if e = checkJobFileBudget(dir, finalPath, int64(len(out))); e != nil {
			s.Status = "needs_review"
			s.Error = e.Error()
			break
		}
		if e = saveNoOverwriteOrSame(finalPath, out); e != nil {
			s.Status = "needs_review"
			s.Error = "final image storage failed"
			break
		}
		a.File = filepath.ToSlash(filepath.Join(t.ID, name))
		a.NativeSHA256 = digest(data)
		if reason := nativeMismatch(t.Spec, t.Plan, in.Width, in.Height); reason != "" {
			s.Status = "needs_review"
			s.Error = reason
			a.Warnings = append(a.Warnings, reason)
		} else if (t.Plan.Protocol == "openai" || t.Plan.Protocol == "openai-responses") && t.Spec.Resolution != "" {
			nw, nh, err := dimensions(t.Plan.NativeSize)
			if err == nil && nw > 0 && nh > 0 && (in.Width != nw || in.Height != nh) {
				a.Warnings = append(a.Warnings, fmt.Sprintf("Gateway returned %dx%d rather than requested %dx%d; native tier minimum and aspect satisfied, actual pixels retained in metadata.", in.Width, in.Height, nw, nh))
			}
		}
		if (t.Spec.Background == "transparent" && !a.HasTransparency) || (t.Spec.Background == "opaque" && a.HasTransparency) {
			s.Status = "needs_review"
		}
		if r, _, _ := ratioNum(t.Plan.Ratio); r > 0 && absRatio(a.Width, a.Height, r) > .025 {
			s.Status = "needs_review"
		}
		s.Artifacts = append(s.Artifacts, a)
	}
	if len(sources) > 1 {
		for i := range s.Artifacts {
			s.Artifacts[i].Warnings = append(s.Artifacts[i].Warnings, "Gateway returned multiple images from a single-image request.")
		}
	}
	if s.Response != nil {
		s.Response.ProcessingMS = time.Since(processingStart).Milliseconds()
	}
	if e = putState(dir, t.ID, s); e != nil {
		return s, e
	}
	if s.Status != "completed" {
		return s, errors.New("image requires review; raw response preserved")
	}
	return s, nil
}
func absRatio(w, h int, r float64) float64 {
	v := float64(w)/float64(h)/r - 1
	if v < 0 {
		return -v
	}
	return v
}
func legacyPlanMatches(a, b RequestPlan) bool {
	return a.Model == b.Model && a.Family == b.Family && a.Protocol == b.Protocol && a.URL == b.URL && a.NativeSize == b.NativeSize && a.TargetWidth == b.TargetWidth && a.TargetHeight == b.TargetHeight && a.Ratio == b.Ratio && a.Tier == b.Tier
}
func planMatches(a, b RequestPlan) bool {
	return a.Fingerprint != "" && a.Fingerprint == b.Fingerprint && legacyPlanMatches(a, b)
}

// Inspect the current delivery without rewriting historical request state. Missing or
// modified outputs are never counted as completed. Only local recovery may repair them.
func effectiveState(dir string, t Task, s State) State {
	// A killed process may not have journaled its last byte count. Report the
	// observed file size separately; it is not a verified transport completion.
	if s.Response != nil {
		ev := *s.Response
		if info, e := os.Lstat(partialPath(dir, t.ID)); e == nil && info.Mode().IsRegular() {
			n := info.Size()
			ev.PartialOnDiskBytes = &n
		}
		s.Response = &ev
	}
	if s.Status != "completed" {
		if verifiedPartial(dir, t.ID, s) {
			s.Status = "recoverable"
			s.Error = "verified complete response awaiting local commit; no paid request"
			return s
		}
		if s.Status == "pending" && (hasPartial(dir, t.ID) || s.Response != nil || hasAttemptArchive(dir, t.ID)) {
			s.Status = "unknown"
			s.Error = "prior response evidence exists; no automatic resend"
			return s
		}
		if s.Response != nil && !s.Response.BodyComplete {
			if _, e := os.Lstat(rawPath(dir, t.ID)); e == nil {
				s.Status = "integrity_failed"
				s.Error = "raw response has no verified completion marker; no resend"
				return s
			}
		}
		if has([]string{"received", "in_flight"}, s.Status) || (s.Status == "unknown" && s.Response != nil && s.Response.BodyComplete) {
			raw, e := readLimited(rawPath(dir, t.ID), maxResponse)
			if e == nil && (s.RawSHA256 == "" || digest(raw) == s.RawSHA256) {
				s.Status = "recoverable"
				s.Error = "response available; recover without another paid request"
			} else if s.Status == "in_flight" && os.IsNotExist(e) && (s.Response == nil || !s.Response.BodyComplete) {
				s.Status = "unknown"
				s.Error = "prior request outcome unknown; no automatic resend"
			} else {
				s.Status = "integrity_failed"
				s.Error = "response missing or hash mismatch; no automatic resend"
			}
		}
		return s
	}
	valid := len(s.Artifacts) > 0
	for _, a := range s.Artifacts {
		if !validArtifact(dir, t.ID, a) {
			valid = false
			break
		}
	}
	if !valid {
		s.Status = "integrity_failed"
		s.Error = "completed artifact missing or hash mismatch"
		if raw, e := readLimited(rawPath(dir, t.ID), maxResponse); e == nil && (s.RawSHA256 == "" || digest(raw) == s.RawSHA256) {
			s.Status = "recoverable"
			s.Error = "delivery missing or modified; stored response available; recover locally (move conflicting damaged files aside first)"
		}
		return s
	}
	for _, a := range s.Artifacts {
		if reason := nativeMismatch(t.Spec, t.Plan, a.NativeWidth, a.NativeHeight); reason != "" {
			s.Status = "needs_review"
			s.Error = reason
			return s
		}
	}
	return s
}
func validArtifact(dir, id string, a Artifact) bool {
	if !strings.HasPrefix(a.File, id+"/") || strings.Count(a.File, "/") != 1 || strings.Contains(a.File, "..") || strings.Contains(a.File, "\\") || a.SHA256 == "" {
		return false
	}
	b, e := readLimited(filepath.Join(dir, filepath.FromSlash(a.File)), maxOutputImage)
	return e == nil && digest(b) == a.SHA256
}

// An rc.1 pending task has no full historical fingerprint. A human must review the
// existing manifest and explicitly adopt a freshly validated plan before any POST.
func migrateLegacy(root, dir string, b Binding, c LocalConfig, r Registry) error {
	unlock, e := lockJob(dir)
	if e != nil {
		return e
	}
	defer unlock()
	m, e := loadJob(dir)
	if e != nil {
		return e
	}
	if m.SchemaVersion != 0 {
		return errors.New("job already uses current schema")
	}
	for i, t := range m.Tasks {
		s, e := readState(dir, t.ID)
		if e != nil {
			return e
		}
		if s.Status != "pending" {
			continue
		}
		if _, e = os.Stat(rawPath(dir, t.ID)); !os.IsNotExist(e) {
			continue
		}
		spec, e := taskSpec(dir, t)
		if e != nil {
			return e
		}
		p, e := makePlan(root, b, c, r, spec, true)
		if e != nil {
			return e
		}
		if !legacyPlanMatches(p, t.Plan) {
			return errors.New("legacy plan route/size changed; migration refused")
		}
		p.Body = nil
		p.Spec = Spec{}
		p.Endpoint = Endpoint{}
		p.ContentType = ""
		m.Tasks[i].Plan = p
	}
	m.SchemaVersion = jobSchemaVersion
	return writeJSON(filepath.Join(dir, "manifest.json"), m)
}
func runJob(root, dir string, b Binding, c LocalConfig, r Registry, recoverOnly, continuePending bool, recoverUpscale ...bool) (JobReport, error) {
	return runJobPolicy(root, dir, b, c, r, recoverOnly, continuePending, false, recoverUpscale...)
}

func runJobPolicy(root, dir string, b Binding, c LocalConfig, r Registry, recoverOnly, continuePending, autoRetry bool, recoverUpscale ...bool) (JobReport, error) {
	unlock, e := lockJob(dir)
	if e != nil {
		return JobReport{}, e
	}
	defer unlock()
	m, e := loadJob(dir)
	if e != nil {
		return JobReport{}, e
	}
	blocked := false
	var stop error
	for _, t := range m.Tasks {
		if recoverOnly && len(recoverUpscale) > 0 && recoverUpscale[0] {
			t.Spec.AllowUpscale = true
		}
		s, e := readState(dir, t.ID)
		if e != nil {
			stop = errors.New("cannot read task state; stop before sending")
			break
		}
		if s.Status == "completed" && effectiveState(dir, t, s).Status == "completed" {
			continue
		}
		if _, e := os.Stat(rawPath(dir, t.ID)); e == nil || verifiedPartial(dir, t.ID, s) {
			_, e = recoverTask(dir, t, s, c)
			if e != nil {
				blocked = true
				stop = e
			}
			continue
		}
		if s.Status != "pending" || hasPartial(dir, t.ID) || s.Response != nil || hasAttemptArchive(dir, t.ID) {
			blocked = true
			stop = errors.New("prior request incomplete or failed; never automatically resend")
			continue
		}
		if recoverOnly || blocked && !continuePending {
			continue
		}
		spec, e := taskSpec(dir, t)
		if e != nil {
			stop = e
			break
		} // Re-read credentials before EVERY paid request, including batch items.
		currentBinding, e := loadBinding(root)
		if e != nil {
			stop = e
			break
		}
		currentConfig, e := loadLocal(root)
		if e != nil {
			stop = e
			break
		}
		currentRegistry, e := loadRegistry(root)
		if e != nil {
			stop = e
			break
		}
		p, e := makePlan(root, currentBinding, currentConfig, currentRegistry, spec, true)
		if e != nil {
			stop = e
			break
		}
		if t.Plan.Fingerprint == "" {
			stop = errors.New("legacy pending task has no request fingerprint; review manifest and use migrate before resume")
			break
		}
		if !planMatches(p, t.Plan) {
			stop = errors.New("request plan changed; create a new job rather than modifying a pending approved plan")
			break
		}
		if e = checkJobBudget(dir, int64(maxResponse+(1<<20))); e != nil {
			stop = e
			break
		}
		if autoRetry && m.MaxAttempts == maxGenerationAttempts {
			e = executeFreshTask(root, dir, t, p, currentConfig)
		} else {
			fmt.Fprintln(os.Stderr, "REQUEST", t.ID, p.Model, p.Protocol)
			e = receive(dir, t.ID, p, currentConfig.Defaults.Timeout)
			if e == nil {
				s, e = readState(dir, t.ID)
				if e == nil {
					_, e = recoverTask(dir, t, s, currentConfig)
				}
			}
		}
		if e != nil {
			stop = e
			break
		}
	}
	rep, e := reportJob(dir, m)
	if e != nil {
		return rep, e
	}
	if stop != nil {
		return rep, stop
	}
	if rep.Completed != rep.Total {
		return rep, errors.New("job is not fully complete; inspect report and resume/recover")
	}
	return rep, nil
}
func reportJob(dir string, m Manifest) (JobReport, error) {
	rep := JobReport{Job: dir, Total: len(m.Tasks), StatusCounts: map[string]int{}}
	seen := map[string]bool{}
	for _, t := range m.Tasks {
		s, e := readState(dir, t.ID)
		if e != nil {
			return rep, e
		}
		recorded := s
		s = effectiveState(dir, t, s)
		rep.StatusCounts[s.Status]++
		if s.Status == "unknown" {
			rep.Unknown++
		}
		for i := range s.Artifacts {
			a := &s.Artifacts[i]
			a.Duplicate = seen[a.SHA256]
			seen[a.SHA256] = true
		}
		if s.Status == "completed" {
			rep.Completed++
		}
		if has([]string{"needs_review", "recoverable", "integrity_failed"}, s.Status) {
			rep.NeedsReview++
		}
		attempts, e := attemptHistory(dir, t.ID, recorded)
		if e != nil {
			return rep, e
		}
		rep.Tasks = append(rep.Tasks, TaskReport{ID: t.ID, Name: t.Spec.Name, Model: t.Plan.Model, Protocol: t.Plan.Protocol, State: s, Attempts: attempts})
	}
	if cs, e := contactSheet(dir, rep); e == nil {
		rep.ContactSheet = cs
	}
	quality := makeQualityReport(dir, m, rep)
	rep.NeedsVisualReview = quality.NeedsReview
	if e := writeJSON(filepath.Join(dir, "report.json"), rep); e != nil {
		return rep, e
	}
	if e := writeJSON(filepath.Join(dir, "quality-report.json"), quality); e != nil {
		return rep, e
	}
	return rep, nil
}
func contactSheet(dir string, r JobReport) (string, error) {
	var paths []string
	for _, t := range r.Tasks {
		for _, a := range t.State.Artifacts {
			if validArtifact(dir, t.ID, a) {
				paths = append(paths, a.File)
				break
			}
		}
	}
	if len(paths) == 0 {
		return "", errors.New("no images")
	}
	if len(paths) > 36 {
		paths = paths[:36]
	}
	const cell = 192
	cols := min(4, len(paths))
	rows := (len(paths) + cols - 1) / cols
	canvas := image.NewRGBA(image.Rect(0, 0, cols*cell, rows*cell))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{235, 235, 235, 255}), image.Point{}, draw.Src)
	for i, p := range paths {
		if strings.Contains(p, "..") || strings.Contains(p, "\\") {
			continue
		}
		b, e := readLimited(filepath.Join(dir, filepath.FromSlash(p)), maxOutputImage)
		if e != nil {
			continue
		}
		_, im, e := decodeVerified(b)
		if e != nil {
			continue
		}
		w, h := im.Bounds().Dx(), im.Bounds().Dy()
		f := float64(cell-12) / float64(max(w, h))
		nw, nh := max(1, int(float64(w)*f)), max(1, int(float64(h)*f))
		thumb := scaled(im, nw, nh)
		x := i%cols*cell + (cell-nw)/2
		y := i/cols*cell + (cell-nh)/2
		draw.Draw(canvas, image.Rect(x, y, x+nw, y+nh), thumb, image.Point{}, draw.Over)
	}
	var buf bytes.Buffer
	if e := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: 85}); e != nil {
		return "", e
	}
	if e := writeAtomic(filepath.Join(dir, "contact-sheet.jpg"), buf.Bytes()); e != nil {
		return "", e
	}
	return "contact-sheet.jpg", nil
}
