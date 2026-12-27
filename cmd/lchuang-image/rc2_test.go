package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func writeTest(t *testing.T, p string, b []byte) {
	t.Helper()
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
}
func mustJob(t *testing.T, root string, b Binding, c LocalConfig, r Registry, specs ...Spec) (string, Manifest) {
	t.Helper()
	d, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, specs)
	if e != nil {
		t.Fatal(e)
	}
	return d, m
}
func mockImages(t *testing.T, width, height int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	data := base64.StdEncoding.EncodeToString(fixturePNG(t, width, height, false))
	count := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Method != "POST" {
			t.Error("unexpected method")
		}
		if strings.Contains(r.URL.Path, "/models/") {
			fmt.Fprintf(w, `{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":%q}}]}}]}`, data)
		} else {
			fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, data)
		}
	}))
	t.Cleanup(server.Close)
	return server, count
}

func TestRC2BatchOverrides(t *testing.T) {
	p := filepath.Join(t.TempDir(), "batch.json")
	writeTest(t, p, []byte(`{"defaults":{"prompt":"default","allow_upscale":true,"no_optimize":true,"quality":"high","images":["default.png"]},"shared_images":["shared.png"],"tasks":[{"prompt":"one","allow_upscale":false,"no_optimize":false,"quality":"","images":[]},{"prompt":"two"},{"prompt":"three","images":["other.png"]}]}`))
	s, e := readBatch(p)
	if e != nil || len(s) != 3 {
		t.Fatal(e)
	}
	if s[0].AllowUpscale || s[0].NoOptimize || s[0].Quality != "" || len(s[0].Images) != 1 {
		t.Fatal("explicit false/empty ignored", s[0])
	}
	if !s[1].AllowUpscale || !s[1].NoOptimize || s[1].Quality != "high" || len(s[1].Images) != 2 || filepath.Base(s[1].Images[1]) != "default.png" {
		t.Fatal("inheritance mutated", s[1])
	}
	if len(s[2].Images) != 2 || filepath.Base(s[2].Images[1]) != "other.png" {
		t.Fatal("array override failed")
	}
	for _, raw := range []string{`{"tasks":[null]}`, `{"defaults":{"allow_upscale":null},"tasks":[{"prompt":"x"}]}`, `{"tasks":[{"prompt":"x","allow_upscale":null}]}`, `{"tasks":[{"prompt":"x","typo":true}]}`, `{"defaults":{"typo":true},"tasks":[{"prompt":"x"}]}`} {
		writeTest(t, p, []byte(raw))
		if _, e := readBatch(p); e == nil {
			t.Fatal("accepted invalid batch", raw)
		}
	}
}
func TestRC2Fingerprints(t *testing.T) {
	root, b, c, r := rootFixture(t, "https://relay.example/v1")
	img1, img2 := filepath.Join(root, "1.png"), filepath.Join(root, "2.png")
	writeTest(t, img1, fixturePNG(t, 64, 64, false))
	writeTest(t, img2, fixturePNG(t, 64, 64, true))
	spec := Spec{Model: defaultModel, Prompt: "one", Quality: "low", Images: []string{img1, img2}, Mask: img2, Size: "128x128"}
	plan := func(s Spec) RequestPlan {
		t.Helper()
		p, e := makePlan(root, b, c, r, s, true)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	p := plan(spec)
	p2 := plan(spec)
	if !planMatches(p, p2) || !bytes.Equal(p.Body, p2.Body) {
		t.Fatal("multipart not deterministic")
	}
	for _, tc := range []struct {
		name   string
		change func(*Spec)
	}{{"prompt", func(s *Spec) { s.Prompt = "two" }}, {"quality", func(s *Spec) { s.Quality = "high" }}, {"order", func(s *Spec) { s.Images = []string{img2, img1} }}, {"mask", func(s *Spec) { s.Mask = img1 }}, {"resize", func(s *Spec) { s.Resize = "crop" }}, {"upscale", func(s *Spec) { s.AllowUpscale = true }}, {"optimization", func(s *Spec) { s.NoOptimize = true }}} {
		t.Run(tc.name, func(t *testing.T) {
			s := spec
			tc.change(&s)
			if planMatches(p, plan(s)) {
				t.Fatal("changed plan matched")
			}
		})
	}
	writeTest(t, b.AuthPath, []byte(`{"OPENAI_API_KEY":"new-key"}`))
	if !planMatches(p, plan(spec)) {
		t.Fatal("key rotation altered plan")
	}
	blob, _ := json.Marshal(p)
	if bytes.Contains(blob, []byte("test-only-key")) || bytes.Contains(blob, []byte("new-key")) {
		t.Fatal("key serialized")
	}
}
func TestRC2TamperedPendingNoPost(t *testing.T) {
	server, count := mockImages(t, 64, 64)
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m := mustJob(t, root, b, c, r, Spec{Prompt: "original"})
	m.Tasks[0].Spec.Prompt = "changed"
	if e := writeJSON(filepath.Join(dir, "manifest.json"), m); e != nil {
		t.Fatal(e)
	}
	if _, e := runJob(root, dir, b, c, r, false, false); e == nil || count.Load() != 0 {
		t.Fatal("altered pending request sent", e, count.Load())
	}
}
func TestRC2NativeTierReview(t *testing.T) {
	for _, model := range []string{defaultModel, "gemini-nano-banana-3"} {
		t.Run(model, func(t *testing.T) {
			server, count := mockImages(t, 64, 64)
			root, b, c, r := rootFixture(t, server.URL+"/v1")
			dir, m := mustJob(t, root, b, c, r, Spec{Model: model, Prompt: "4K", Resolution: "4K", Ratio: "1:1", Size: "64x64"})
			if model == defaultModel && m.Tasks[0].Plan.NativeSize == "64x64" {
				t.Fatal("tier overridden by target")
			}
			rep, e := runJob(root, dir, b, c, r, false, false)
			if e == nil || rep.Completed != 0 || rep.NeedsReview != 1 || count.Load() != 1 {
				t.Fatal(rep, e, count.Load())
			}
			a := rep.Tasks[0].State.Artifacts[0]
			if a.NativeWidth != 64 || a.Width != 64 || !strings.Contains(rep.Tasks[0].State.Error, "native") {
				t.Fatal(a)
			}
			if _, e = runJob(root, dir, b, c, r, true, false, true); e == nil || count.Load() != 1 {
				t.Fatal("local processing disguised native mismatch or sent POST", e)
			}
		})
	}
}
func TestRC2NativeChecks(t *testing.T) {
	for _, tc := range []struct {
		spec Spec
		plan RequestPlan
		w, h int
		bad  bool
	}{
		{Spec{Resolution: "4K"}, RequestPlan{Protocol: "openai", NativeSize: "3840x2160"}, 3840, 2160, false},
		{Spec{Resolution: "4K"}, RequestPlan{Protocol: "openai", NativeSize: "3840x2160"}, 1920, 1080, true},
		{Spec{}, RequestPlan{Protocol: "openai", NativeSize: "1536x864", Ratio: "16:9"}, 1672, 941, false},
		{Spec{Resolution: "4K"}, RequestPlan{Protocol: "gemini", NativeSize: "4K 16:9", Tier: "4K"}, 4096, 2304, false},
		{Spec{Resolution: "4K"}, RequestPlan{Protocol: "gemini", NativeSize: "4K 16:9", Tier: "4K"}, 4096, 4096, true},
		{Spec{Resolution: "4K"}, RequestPlan{Protocol: "gemini", NativeSize: "4K 16:9", Tier: "4K"}, 1280, 720, true},
	} {
		if (nativeMismatch(tc.spec, tc.plan, tc.w, tc.h) != "") != tc.bad {
			t.Fatal(tc)
		}
	}
}
func TestRC2DeliveryStatusAndRawIntegrity(t *testing.T) {
	server, count := mockImages(t, 64, 64)
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m := mustJob(t, root, b, c, r, Spec{Prompt: "test"})
	rep, e := runJob(root, dir, b, c, r, false, false)
	if e != nil {
		t.Fatal(e)
	}
	st := rep.Tasks[0].State
	if st.RawSHA256 == "" || st.Artifacts[0].NativeSHA256 == "" {
		t.Fatal("missing hashes")
	}
	final := filepath.Join(dir, filepath.FromSlash(st.Artifacts[0].File))
	if e = os.Remove(final); e != nil {
		t.Fatal(e)
	}
	rep, e = reportJob(dir, m)
	if e != nil || rep.Completed != 0 || rep.StatusCounts["recoverable"] != 1 {
		t.Fatal(rep, e)
	}
	rep, e = runJob(root, dir, b, c, r, true, false)
	if e != nil || rep.Completed != 1 || count.Load() != 1 {
		t.Fatal(rep, e)
	}
	writeTest(t, final, []byte("corrupt"))
	rep, e = reportJob(dir, m)
	if e != nil || rep.Completed != 0 || rep.StatusCounts["recoverable"] != 1 {
		t.Fatal(rep, e)
	}
	raw := rawPath(dir, m.Tasks[0].ID)
	writeTest(t, raw, []byte(`{"data":[]}`))
	rep, e = reportJob(dir, m)
	if e != nil || rep.StatusCounts["integrity_failed"] != 1 {
		t.Fatal(rep, e)
	}
	if _, e = runJob(root, dir, b, c, r, true, false); e == nil || count.Load() != 1 {
		t.Fatal("tampered response recovered or resent", e)
	}
}
func TestRC2LegacyMigrationAndCrossVersion(t *testing.T) {
	server, count := mockImages(t, 64, 64)
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m := mustJob(t, root, b, c, r, Spec{Prompt: "already sent"}, Spec{Prompt: "pending"})
	// Send only one request, then mimic actual legacy manifest (no schema/fingerprint).
	s, e := taskSpec(dir, m.Tasks[0])
	if e != nil {
		t.Fatal(e)
	}
	p, e := makePlan(root, b, c, r, s, true)
	if e != nil {
		t.Fatal(e)
	}
	if e = receive(dir, m.Tasks[0].ID, p, 30); e != nil {
		t.Fatal(e)
	}
	st, e := readState(dir, m.Tasks[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	st.RawSHA256 = ""
	if e = putState(dir, m.Tasks[0].ID, st); e != nil {
		t.Fatal(e)
	}
	m.SchemaVersion = 0
	m.Version = "3.0.0-rc.1"
	for i := range m.Tasks {
		m.Tasks[i].Plan.Fingerprint = ""
	}
	path := filepath.Join(dir, "manifest.json")
	if e = writeJSON(path, m); e != nil {
		t.Fatal(e)
	}
	rep, e := runJob(root, dir, b, c, r, true, false)
	if e == nil || rep.Completed != 1 || count.Load() != 1 {
		t.Fatal(rep, e)
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e == nil || count.Load() != 1 {
		t.Fatal("legacy pending auto-sent")
	}
	if e = migrateLegacy(root, dir, b, c, r); e != nil || count.Load() != 1 {
		t.Fatal(e)
	}
	migrated, e := loadJob(dir)
	if e != nil || migrated.SchemaVersion != 1 || migrated.Tasks[1].Plan.Fingerprint == "" {
		t.Fatal(e)
	}
	migrated.Version = "3.0.99"
	if e = writeJSON(path, migrated); e != nil {
		t.Fatal(e)
	}
	rep, e = runJob(root, dir, b, c, r, false, false)
	if e != nil || rep.Completed != 2 || count.Load() != 2 {
		t.Fatal(rep, e, count.Load())
	}
	migrated.SchemaVersion = 99
	if e = writeJSON(path, migrated); e != nil {
		t.Fatal(e)
	}
	if _, e = loadJob(dir); e == nil {
		t.Fatal("unknown schema accepted")
	}
}
func TestRC2UnknownTierAndModelDiscovery(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.URL.Path != "/v1/models" || r.Method != "GET" {
			t.Error("bad discovery route")
		}
		if r.URL.Query().Get("pageToken") == "" {
			fmt.Fprint(w, `{"models":[{"name":"models/gemini-future-image"}],"nextPageToken":"next"}`)
		} else {
			fmt.Fprint(w, `{"models":[{"name":"models/gemini-future-image"},{"name":"models/gemini-next-image"}]}`)
		}
	}))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	for _, model := range []string{"gpt-image-future", "gemini-future-image"} {
		if _, e := makePlan(root, b, c, r, Spec{Model: model, Prompt: "test", Resolution: "4K"}, true); e == nil {
			t.Fatal("unknown native tier accepted")
		}
		if _, e := makePlan(root, b, c, r, Spec{Model: model, Prompt: "test", Size: "128x128"}, true); e != nil {
			t.Fatal("basic unknown-model plan failed", e)
		}
	}
	ep, e := resolveEndpoint(b, c, "gemini", true)
	if e != nil {
		t.Fatal(e)
	}
	ep.Protocol = "gemini-v1"
	ids, complete, e := discoverModels(ep)
	if e != nil || !complete || len(ids) != 2 || count.Load() != 2 {
		t.Fatal(ids, complete, e, count.Load())
	}
}
func TestRC2RetryAfterAndVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Retry-After", "120"); w.WriteHeader(429) }))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m := mustJob(t, root, b, c, r, Spec{Prompt: "test"})
	if _, e := runJob(root, dir, b, c, r, false, false); e == nil {
		t.Fatal("429 succeeded")
	}
	s, e := readState(dir, m.Tasks[0].ID)
	if e != nil || s.RetryAfter != "120" {
		t.Fatal(s, e)
	}
	if retryAfterValue("api-secret") || retryAfterValue("-1") {
		t.Fatal("unsafe retry-after")
	}
	v, e := os.ReadFile("../../skill/lchuang-image-api/VERSION")
	if e != nil || version != strings.TrimSpace(string(v)) {
		t.Fatal("version mismatch")
	}
}

// Exercise real CLI argument parsing, stdout JSON, exit codes and HTTP behavior
// in a subprocess, without requiring any external gateway or real API key.
func TestRC2CLIHelper(t *testing.T) {
	if os.Getenv("LCHUANG_RC2_CLI_HELPER") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			if e := execute(os.Args[i+1:]); e != nil {
				fmt.Fprintln(os.Stderr, "ERROR:", e)
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
	os.Exit(2)
}
func TestRC2CLIFlow(t *testing.T) {
	server, count := mockImages(t, 64, 64)
	root, _, _, _ := rootFixture(t, server.URL+"/v1")
	self, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cli := func(args ...string) ([]byte, error) {
		t.Helper()
		cmd := exec.Command(self, append([]string{"-test.run=^TestRC2CLIHelper$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "LCHUANG_RC2_CLI_HELPER=1", "GORACE=atexit_sleep_ms=0")
		return cmd.Output()
	}
	raw, e := cli("version")
	if e != nil || strings.TrimSpace(string(raw)) != version {
		t.Fatal(string(raw), e)
	}
	raw, e = cli("doctor", "--skill-dir", root)
	if e != nil || !bytes.Contains(raw, []byte(`"status": "PASS"`)) || bytes.Contains(raw, []byte("test-only-key")) {
		t.Fatal(string(raw), e)
	}
	raw, e = cli("plan", "--skill-dir", root, "--prompt", "offline plan", "--model", "gemini-future-image")
	if e != nil || !bytes.Contains(raw, []byte("gemini-future-image")) || count.Load() != 0 {
		t.Fatal(string(raw), e)
	}
	raw, e = cli("run", "--skill-dir", root, "--prompt", "CLI test", "--out-dir", filepath.Join(root, "out"))
	if e != nil {
		t.Fatal(string(raw), e)
	}
	var rep JobReport
	if e = json.Unmarshal(raw, &rep); e != nil || rep.Completed != 1 || count.Load() != 1 {
		t.Fatal(string(raw), e)
	}
	file := filepath.Join(rep.Job, filepath.FromSlash(rep.Tasks[0].State.Artifacts[0].File))
	if e = os.Remove(file); e != nil {
		t.Fatal(e)
	}
	raw, e = cli("status", "--skill-dir", root, "--job", rep.Job)
	if e != nil {
		t.Fatal(e)
	}
	var missing JobReport
	if e = json.Unmarshal(raw, &missing); e != nil || missing.Completed != 0 || missing.StatusCounts["recoverable"] != 1 {
		t.Fatal(string(raw), e)
	}
	raw, e = cli("recover", "--skill-dir", root, "--job", rep.Job)
	if e != nil {
		t.Fatal(string(raw), e)
	}
	var recovered JobReport
	if e = json.Unmarshal(raw, &recovered); e != nil || recovered.Completed != 1 || count.Load() != 1 {
		t.Fatal(string(raw), e)
	}
}
func TestRC2RejectDuplicateJSON(t *testing.T) {
	for _, raw := range []string{`{"gateway":{"base_url":"https://a.invalid/v1","base_url":"https://b.invalid/v1"}}`, `{"defaults":{"allow_upscale":false,"allow_upscale":true},"tasks":[{"prompt":"test"}]}`} {
		var v map[string]any
		if strictJSON([]byte(raw), &v) == nil {
			t.Fatal("duplicate accepted")
		}
	}
}

// Exercise the independent-config installation path with missing Codex files,
// an explicit staged skill directory, and no network or real credentials.
func TestRC2IndependentInstallCLI(t *testing.T) {
	root, b, _, _ := rootFixture(t, "https://relay.example/v1")
	if err := os.RemoveAll(filepath.Dir(b.ConfigPath)); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(root, "config.local.json")
	const key = "offline-independent-test"
	writeTest(t, local, []byte(`{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"offline-independent-test"}}`))
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cli := func(args ...string) ([]byte, error) {
		cmd := exec.Command(self, append([]string{"-test.run=^TestRC2CLIHelper$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "LCHUANG_RC2_CLI_HELPER=1", "GORACE=atexit_sleep_ms=0")
		return cmd.Output()
	}
	raw, err := cli("bind", "--skill-dir", root, "--config", b.ConfigPath, "--auth", b.AuthPath, "--yes")
	if err != nil || !bytes.Contains(raw, []byte("BIND: PASS")) || bytes.Contains(raw, []byte(key)) {
		t.Fatal("independent bind failed", err)
	}
	raw, err = cli("doctor", "--skill-dir", root)
	if err != nil || bytes.Contains(raw, []byte(key)) {
		t.Fatal("independent doctor failed", err)
	}
	var rep struct {
		Status   string     `json:"status"`
		Network  bool       `json:"network_request"`
		Gateways []Endpoint `json:"gateways"`
	}
	if err = json.Unmarshal(raw, &rep); err != nil || rep.Status != "PASS" || rep.Network || len(rep.Gateways) != 2 {
		t.Fatal("invalid doctor report", err)
	}
	for _, ep := range rep.Gateways {
		if ep.URL != "https://independent.invalid/v1" || ep.Source != "Skill config.local.json" || ep.KeySource != "Skill config.local.json" || !ep.Approved {
			t.Fatal("wrong gateway selection")
		}
	}
	if err = os.Remove(local); err != nil {
		t.Fatal(err)
	}
	if _, err = cli("doctor", "--skill-dir", root); err == nil {
		t.Fatal("missing independent config did not fail closed")
	}
}
