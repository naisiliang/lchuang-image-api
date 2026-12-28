package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type failingResponseWriter struct{ b bytes.Buffer }

func (w *failingResponseWriter) Write(p []byte) (int, error) {
	n, _ := w.b.Write(p[:min(len(p), 3)])
	return n, errors.New("fake disk error with private data")
}
func TestRC3BoundedResponse(t *testing.T) {
	for _, tc := range []struct {
		name, body, code string
		cap              int64
		read, stored     int64
	}{
		{"under", "abcdef", "", 8, 6, 6}, {"exact", "abcdef", "", 6, 6, 6}, {"over", "abcdef", "response_too_large", 4, 5, 4}, {"empty", "", "", 4, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ev ResponseEvidence
			var b bytes.Buffer
			h, code := copyBoundedResponse(&b, strings.NewReader(tc.body), tc.cap, &ev)
			if code != tc.code || ev.ReadBytes != tc.read || ev.StoredBytes != tc.stored || h != digest(b.Bytes()) || int64(b.Len()) != tc.stored {
				t.Fatalf("%s %+v", code, ev)
			}
		})
	}
	t.Run("disk_write_failure", func(t *testing.T) {
		var ev ResponseEvidence
		w := &failingResponseWriter{}
		h, code := copyBoundedResponse(w, strings.NewReader("abcdef"), 8, &ev)
		if code != "storage_write_failed" || ev.ReadBytes != 6 || ev.StoredBytes != 3 || h != digest(w.b.Bytes()) {
			t.Fatal(code, ev)
		}
	})
}
func rc3Raw(t *testing.T) []byte {
	return []byte(fmt.Sprintf(`{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(fixturePNG(t, 64, 64, false))))
}
func TestRC3InterruptedBatch(t *testing.T) {
	raw := rc3Raw(t)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := count.Add(1)
		w.Header().Set("X-Request-ID", fmt.Sprintf("mock-%d", n))
		if n == 2 {
			w.Header().Set("Content-Length", fmt.Sprint(len(raw)+100))
			w.WriteHeader(200)
			_, _ = w.Write(raw)
			return
		}
		_, _ = w.Write(raw)
	}))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "first"}, {Prompt: "second"}, {Prompt: "third"}})
	if e != nil {
		t.Fatal(e)
	}
	rep, e := runJob(root, dir, b, c, r, false, false)
	if e == nil || rep.Completed != 1 || rep.Unknown != 1 || count.Load() != 2 {
		t.Fatal(rep, e, count.Load())
	}
	id := m.Tasks[1].ID
	s, e := readState(dir, id)
	if e != nil || s.Status != "unknown" || s.HTTPStatus != 200 || s.RequestID != "mock-2" || s.Response == nil || s.Response.ErrorCode != "body_unexpected_eof" || s.Response.BodyComplete || s.Response.StoredBytes != int64(len(raw)) || s.Response.DeclaredBytes == nil || *s.Response.DeclaredBytes != int64(len(raw)+100) {
		t.Fatalf("%+v %+v %v", s, s.Response, e)
	}
	part, e := os.ReadFile(partialPath(dir, id))
	if e != nil || !bytes.Equal(part, raw) || s.Response.PartialSHA256 != digest(part) {
		t.Fatal("partial evidence lost", e)
	}
	if _, e = os.Stat(rawPath(dir, id)); !os.IsNotExist(e) {
		t.Fatal("incomplete transport promoted despite valid JSON")
	}
	for _, recoverOnly := range []bool{true, false} {
		if _, e = runJob(root, dir, b, c, r, recoverOnly, false); e == nil || count.Load() != 2 {
			t.Fatal("unexpected resend", e, count.Load())
		}
	}
	// Explicitly continuing the unsent third task must never resend the second.
	rep, e = runJob(root, dir, b, c, r, false, true)
	if e == nil || rep.Completed != 2 || rep.Unknown != 1 || count.Load() != 3 {
		t.Fatal(rep, e, count.Load())
	}
}
func TestRC3ResponseFaults(t *testing.T) {
	for _, kind := range []string{"declared_oversize", "timeout_after_headers", "no_headers", "empty", "secret_header", "http_429"} {
		t.Run(kind, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				switch kind {
				case "declared_oversize":
					w.Header().Set("Content-Length", fmt.Sprint(maxResponse+1))
					w.WriteHeader(200)
				case "timeout_after_headers":
					w.WriteHeader(200)
					_, _ = io.WriteString(w, "partial")
					w.(http.Flusher).Flush()
					select {
					case <-r.Context().Done():
					case <-time.After(3 * time.Second):
					}
				case "no_headers":
					h := w.(http.Hijacker)
					conn, _, e := h.Hijack()
					if e == nil {
						conn.Close()
					}
				case "empty":
					w.WriteHeader(200)
				case "secret_header":
					w.Header().Set("X-Request-ID", "test-only-key")
					w.Header().Set("Retry-After", "test-only-key")
					w.WriteHeader(200)
				case "http_429":
					w.Header().Set("Retry-After", "30")
					w.WriteHeader(429)
				}
			}))
			defer server.Close()
			root, b, c, r := rootFixture(t, server.URL+"/v1")
			dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "fault"}})
			if e != nil {
				t.Fatal(e)
			}
			task := m.Tasks[0]
			spec, e := taskSpec(dir, task)
			if e != nil {
				t.Fatal(e)
			}
			plan, e := makePlan(root, b, c, r, spec, true)
			if e != nil {
				t.Fatal(e)
			}
			if e = receive(dir, task.ID, plan, 1); e == nil {
				t.Fatal("expected failure")
			}
			s, e := readState(dir, task.ID)
			if e != nil || s.Response == nil {
				t.Fatal(s, e)
			}
			switch kind {
			case "declared_oversize":
				if s.Response.ErrorCode != "declared_response_too_large" || hasPartial(dir, task.ID) {
					t.Fatal(s.Response)
				}
			case "timeout_after_headers":
				if s.Response.ErrorCode != "body_timeout" || s.HTTPStatus != 200 || s.Response.StoredBytes != 7 || !hasPartial(dir, task.ID) {
					t.Fatal(s, s.Response)
				}
			case "no_headers":
				if !strings.HasPrefix(s.Response.ErrorCode, "request_") || s.HTTPStatus != 0 {
					t.Fatal(s, s.Response)
				}
			case "empty", "secret_header":
				if s.Response.ErrorCode != "body_empty" || s.RequestID != "" || s.RetryAfter != "" {
					t.Fatal(s, s.Response)
				}
			case "http_429":
				if s.Status != "http_error" || s.RetryAfter != "30" || s.Response.ErrorCode != "http_status" {
					t.Fatal(s, s.Response)
				}
			}
			j, _ := json.Marshal(s)
			if bytes.Contains(j, []byte("test-only-key")) {
				t.Fatal("credential leaked")
			}
			if e = receive(dir, task.ID, plan, 1); e == nil || count.Load() != 1 {
				t.Fatal("direct resend not blocked", e, count.Load())
			}
		})
	}
}
func TestRC3VerifiedCommitRecovery(t *testing.T) {
	for _, kind := range []string{"verified", "corrupt", "no_marker", "unverified_raw", "pending_with_partial", "legacy_rc2"} {
		t.Run(kind, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1) }))
			defer server.Close()
			root, b, c, r := rootFixture(t, server.URL+"/v1")
			dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "recover"}})
			if e != nil {
				t.Fatal(e)
			}
			task := m.Tasks[0]
			raw := rc3Raw(t)
			s := State{Status: "in_flight", HTTPStatus: 200, RawSHA256: digest(raw), Response: &ResponseEvidence{BodyComplete: true, StoredBytes: int64(len(raw)), ReadBytes: int64(len(raw))}}
			path := partialPath(dir, task.ID)
			switch kind {
			case "corrupt":
				raw[0] = '!'
			case "no_marker":
				s.Response.BodyComplete = false
				s.RawSHA256 = ""
			case "unverified_raw":
				s.Response.BodyComplete = false
				s.RawSHA256 = ""
				path = rawPath(dir, task.ID)
			case "pending_with_partial":
				s = State{Status: "pending"}
			case "legacy_rc2":
				s = State{Status: "received", RawSHA256: digest(raw)}
				path = rawPath(dir, task.ID)
				m.Version = "3.0.0-rc.2"
				if e = writeJSON(filepath.Join(dir, "manifest.json"), m); e != nil {
					t.Fatal(e)
				}
			}
			if e = os.WriteFile(path, raw, 0600); e != nil {
				t.Fatal(e)
			}
			if e = putState(dir, task.ID, s); e != nil {
				t.Fatal(e)
			}
			rep, e := runJob(root, dir, b, c, r, true, false)
			if kind == "verified" || kind == "legacy_rc2" {
				if e != nil || rep.Completed != 1 {
					t.Fatal(rep, e)
				}
			} else {
				if e == nil || rep.Completed != 0 {
					t.Fatal("unverified response recovered", rep, e)
				}
			}
			if _, e = runJob(root, dir, b, c, r, false, false); count.Load() != 0 {
				t.Fatal("recovery triggered POST", e, count.Load())
			}
		})
	}
}
func TestRC3CrossProcessLock(t *testing.T) {
	if dir := os.Getenv("LCHUANG_RC3_LOCK_FIXTURE"); dir != "" {
		unlock, e := lockJob(dir)
		if os.Getenv("LCHUANG_RC3_EXPECT_LOCKED") == "1" {
			if e == nil {
				unlock()
				t.Fatal("second process acquired held lock")
			}
			return
		}
		if e != nil {
			t.Fatal(e)
		}
		unlock()
		return
	}
	dir := t.TempDir()
	unlock, e := lockJob(dir)
	if e != nil {
		t.Fatal(e)
	}
	run := func(locked string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestRC3CrossProcessLock$")
		cmd.Env = append(os.Environ(), "LCHUANG_RC3_LOCK_FIXTURE="+dir, "LCHUANG_RC3_EXPECT_LOCKED="+locked)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("child: %v %s", e, out)
		}
	}
	run("1")
	unlock()
	run("0")
}

// Kill a separate CLI process while it is receiving a body. The original lock
// must remain, and explicit removal after the process has exited cannot turn
// the already-sent request into a pending one.
func TestRC3KilledProcess(t *testing.T) {
	var count atomic.Int32
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("X-Request-ID", "mock-killed")
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "partial-response")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))
	defer server.Close()
	defer close(done)
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "crash"}})
	if e != nil {
		t.Fatal(e)
	}
	id := m.Tasks[0].ID
	cmd := exec.Command(os.Args[0], "-test.run=^TestRC2CLIHelper$", "--", "resume", "--skill-dir", root, "--job", dir)
	cmd.Env = append(os.Environ(), "LCHUANG_RC2_CLI_HELPER=1", "GORACE=atexit_sleep_ms=0")
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	stopped := false
	defer func() {
		if !stopped {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		info, err := os.Stat(partialPath(dir, id))
		if err == nil && info.Size() > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child never saved partial response")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if e = cmd.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	_ = cmd.Wait()
	stopped = true
	if _, e = lockJob(dir); e == nil {
		t.Fatal("lost stale lock")
	}
	// This is the test equivalent of human-confirmed unlock after process exit.
	if e = os.RemoveAll(filepath.Join(dir, ".job-lock")); e != nil {
		t.Fatal(e)
	}
	rep, e := runJob(root, dir, b, c, r, false, false)
	if e == nil || rep.Unknown != 1 || count.Load() != 1 {
		t.Fatal(rep, e, count.Load())
	}
	s := rep.Tasks[0].State
	if s.HTTPStatus != 200 || s.RequestID != "mock-killed" || s.Response == nil || s.Response.PartialOnDiskBytes == nil || *s.Response.PartialOnDiskBytes != 16 || s.Response.BodyComplete {
		t.Fatal(s, s.Response)
	}
}

func TestRC3LegacyPendingPlan(t *testing.T) {
	raw := rc3Raw(t)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1); _, _ = w.Write(raw) }))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "rc2 pending"}})
	if e != nil {
		t.Fatal(e)
	}
	m.Version = "3.0.0-rc.2"
	if e = writeJSON(filepath.Join(dir, "manifest.json"), m); e != nil {
		t.Fatal(e)
	}
	rep, e := runJob(root, dir, b, c, r, false, false)
	if e != nil || rep.Completed != 1 || count.Load() != 1 {
		t.Fatal(rep, e, count.Load())
	}
}
