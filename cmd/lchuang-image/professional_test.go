package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestProfessionalBatchPreview(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1); http.Error(w, "unexpected network", 500) }))
	defer srv.Close()
	root, b, c, r := rootFixture(t, srv.URL+"/v1")
	ref := filepath.Join(root, "参考 image.png")
	writeTest(t, ref, fixturePNG(t, 64, 64, false))
	path := filepath.Join(root, "batch.json")
	raw, e := json.Marshal(map[string]any{"shared_images": []string{ref}, "defaults": map[string]any{"no_optimize": true, "allow_upscale": true}, "tasks": []any{map[string]any{"prompt": "主图", "no_optimize": false, "allow_upscale": false}, map[string]any{"prompt": "细节", "workflow": "product-macro"}}})
	if e != nil {
		t.Fatal(e)
	}
	writeTest(t, path, raw)
	specs, e := readBatch(path)
	if e != nil {
		t.Fatal(e)
	}
	p, e := previewBatch(root, b, c, r, specs)
	if e != nil || p.NetworkRequest || p.PlannedRequests != 2 || len(p.Tasks) != 2 || p.Tasks[0].Plan.Model != defaultModel || p.Tasks[0].ReferenceCount != 1 || !p.Tasks[0].Optimize || p.Tasks[0].AllowUpscale || p.Tasks[1].Optimize || !p.Tasks[1].AllowUpscale {
		t.Fatal(p, e)
	}
	data, _ := json.Marshal(p)
	if bytes.Contains(data, []byte("test-only-key")) || bytes.Contains(data, []byte("主图")) || bytes.Contains(data, []byte("b64_json")) {
		t.Fatal("private request contents in preview")
	}
	if p.Tasks[0].Plan.Body != nil || p.Tasks[0].Plan.Endpoint != (Endpoint{}) {
		t.Fatal("private fields retained")
	}
	if e = execute([]string{"batch-plan", "--skill-dir", root, "--plan", path}); e != nil {
		t.Fatal(e)
	}
	specs[1].Images = []string{filepath.Join(root, "missing.png")}
	if p, e = previewBatch(root, b, c, r, specs); e == nil || len(p.Tasks) != 0 {
		t.Fatal("invalid later task accepted")
	}
	if posts.Load() != 0 {
		t.Fatal("offline preview sent HTTP")
	}
}
func TestProfessionalCapabilitiesAndPrompt(t *testing.T) {
	root, _, _, r := rootFixture(t, "https://relay.example/v1")
	for _, tc := range []struct {
		model, family string
		known         bool
	}{{"gpt-image-2", "openai", true}, {"gemini-nano-banana-3", "gemini", true}, {"gpt-image-future-test", "openai", false}, {"gemini-nano-banana-future-test", "gemini", false}} {
		c, known, e := modelCapability(r, Spec{Model: tc.model})
		if e != nil || known != tc.known || c.Family != tc.family {
			t.Fatal(tc, c, known, e)
		}
		if !known && (len(c.Tiers) > 0 || len(c.Quality) > 0 || c.Mask) {
			t.Fatal("unverified advanced capabilities")
		}
		if e = execute([]string{"capabilities", "--skill-dir", root, "--model", tc.model}); e != nil {
			t.Fatal(e)
		}
	}
	for _, wf := range []string{"product-macro", "editorial-layout", "architecture"} {
		s := Spec{Prompt: "保留用户意图", Workflow: wf, Preserve: "logo", Negative: "text"}
		p := optimize(s)
		if !strings.HasPrefix(p, s.Prompt) || !strings.Contains(p, "Preserve: logo") || !strings.Contains(p, "Avoid: text") || strings.Contains(p, "Respect the requested medium") {
			t.Fatal(wf, p)
		}
		s.NoOptimize = true
		if optimize(s) != s.Prompt {
			t.Fatal("literal prompt changed")
		}
	}
}
func TestProfessionalAudit(t *testing.T) {
	raw := rc3Raw(t)
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1); _, _ = w.Write(raw) }))
	defer srv.Close()
	root, b, c, r := rootFixture(t, srv.URL+"/v1")
	ref := filepath.Join(root, "ref.png")
	writeTest(t, ref, fixturePNG(t, 64, 64, false))
	specs := []Spec{{Prompt: "one", Images: []string{ref}, Size: "64x64"}, {Prompt: "two", Images: []string{ref}, Size: "64x64"}}
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, specs)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(statePath(dir, m.Tasks[0].ID))
	rep, e := auditJob(dir)
	if e != nil || rep.Status != "PASS" || rep.VisualReview != "not_performed" || rep.NetworkRequest || len(rep.Tasks) != 2 || rep.Tasks[1].Files[0].DuplicateOf == "" {
		t.Fatal(rep, e)
	}
	after, _ := os.ReadFile(statePath(dir, m.Tasks[0].ID))
	if !bytes.Equal(before, after) {
		t.Fatal("audit rewrote state")
	}
	if e = execute([]string{"audit", "--job", dir}); e != nil {
		t.Fatal(e)
	}
	t.Run("metadata", func(t *testing.T) {
		s, e := readState(dir, m.Tasks[0].ID)
		if e != nil {
			t.Fatal(e)
		}
		s.Artifacts[0].Width++
		if e = putState(dir, m.Tasks[0].ID, s); e != nil {
			t.Fatal(e)
		}
		rep, e := auditJob(dir)
		if e != nil || rep.Status != "REVIEW" || !has(rep.Tasks[0].Files[0].Issues, "recorded_metadata_mismatch") {
			t.Fatal(rep, e)
		}
		writeTest(t, statePath(dir, m.Tasks[0].ID), before)
	})
	t.Run("tampered_delivery", func(t *testing.T) {
		s, _ := readState(dir, m.Tasks[0].ID)
		p := filepath.Join(dir, filepath.FromSlash(s.Artifacts[0].File))
		old, _ := os.ReadFile(p)
		writeTest(t, p, []byte("invalid"))
		rep, e := auditJob(dir)
		if e != nil || rep.Status != "REVIEW" || !has(rep.Tasks[0].Files[0].Issues, "artifact_decode_failed") {
			t.Fatal(rep, e)
		}
		writeTest(t, p, old)
	})
	t.Run("missing_reference", func(t *testing.T) {
		p := filepath.Join(dir, filepath.FromSlash(m.Tasks[0].Spec.Images[0]))
		if e := os.Remove(p); e != nil {
			t.Fatal(e)
		}
		rep, e := auditJob(dir)
		if e != nil || rep.Status != "REVIEW" || !has(rep.Tasks[0].Issues, "reference_snapshot_invalid") {
			t.Fatal(rep, e)
		}
	})
	t.Run("lock", func(t *testing.T) {
		unlock, e := lockJob(dir)
		if e != nil {
			t.Fatal(e)
		}
		defer unlock()
		if _, e = auditJob(dir); e == nil {
			t.Fatal("audit ignored active lock")
		}
	})
	if posts.Load() != 2 {
		t.Fatal("audit sent additional requests")
	}
}
func TestProfessionalPendingEvidenceStopsBeforePOST(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1); _, _ = w.Write(rc3Raw(t)) }))
	defer srv.Close()
	root, b, c, r := rootFixture(t, srv.URL+"/v1")
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "uncertain"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = putState(dir, m.Tasks[0].ID, State{Status: "pending", Response: &ResponseEvidence{Started: timeNow()}}); e != nil {
		t.Fatal(e)
	}
	rep, e := runJob(root, dir, b, c, r, false, true)
	if e == nil || rep.Unknown != 1 || posts.Load() != 0 {
		t.Fatal(rep, e, posts.Load())
	}
}
func TestProfessional100SerialMock(t *testing.T) {
	if os.Getenv("LCHUANG_STRESS_100") != "1" {
		t.Skip("opt-in 100-task disk and HTTP regression")
	}
	raw := rc3Raw(t)
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		if r.Method != "POST" {
			http.Error(w, "unexpected method", 400)
			return
		}
		_, _ = w.Write(raw)
	}))
	defer srv.Close()
	root, b, c, r := rootFixture(t, srv.URL+"/v1")
	specs := make([]Spec, 100)
	for i := range specs {
		specs[i] = Spec{Prompt: fmt.Sprintf("mock task %d", i+1)}
	}
	preview, e := previewBatch(root, b, c, r, specs)
	if e != nil || preview.PlannedRequests != 100 || posts.Load() != 0 {
		t.Fatal(e, posts.Load())
	}
	dir, _, e := createJob(root, filepath.Join(root, "out"), b, c, r, specs)
	if e != nil {
		t.Fatal(e)
	}
	rep, e := runJob(root, dir, b, c, r, false, false)
	if e != nil || rep.Completed != 100 || posts.Load() != 100 {
		t.Fatal(e, rep.Completed, posts.Load())
	}
	audit, e := auditJob(dir)
	if e != nil || audit.Status != "PASS" || len(audit.Tasks) != 100 {
		t.Fatal(e, audit.Status, len(audit.Tasks))
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e != nil || posts.Load() != 100 {
		t.Fatal("resume resent", e, posts.Load())
	}
	t.Log("100 mock POSTs; 100 deliveries; offline audit PASS; resume added 0 POSTs")
}
