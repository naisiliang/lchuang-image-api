package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func fixturePNG(t *testing.T, w, h int, alpha bool) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if alpha && x == 0 {
				a = 0
			}
			im.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 100, a})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func rootFixture(t *testing.T, base string) (string, Binding, LocalConfig, Registry) {
	t.Helper()
	root := t.TempDir()
	reg := filepath.Join(root, "registry")
	if e := os.Mkdir(reg, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile("../../skill/lchuang-image-api/registry/models.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(reg, "models.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	cfg := filepath.Join(root, "Codex 配置")
	if e = os.Mkdir(cfg, 0700); e != nil {
		t.Fatal(e)
	}
	b := Binding{ConfigPath: filepath.Join(cfg, "config.toml"), AuthPath: filepath.Join(cfg, "auth.json"), Approved: map[string]string{}}
	if e = os.WriteFile(b.ConfigPath, []byte("model_provider = 'openai'\n[model_providers.lchuang]\nbase_url = '"+base+"'\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(b.AuthPath, []byte(`{"auth_mode":"apikey","OPENAI_API_KEY":"test-only-key"}`), 0600); e != nil {
		t.Fatal(e)
	}
	var c LocalConfig
	c.Security.AllowHTTPLoopback = strings.HasPrefix(base, "http:")
	for _, family := range []string{"openai", "gemini"} {
		b.Approved[family] = base
	}
	if e = writeJSON(filepath.Join(root, "config-paths.json"), b); e != nil {
		t.Fatal(e)
	}
	if e = writeJSON(filepath.Join(root, "config.local.json"), c); e != nil {
		t.Fatal(e)
	}
	r, e := loadRegistry(root)
	if e != nil {
		t.Fatal(e)
	}
	return root, b, c, r
}
func TestCodexTOML(t *testing.T) {
	tests := []struct {
		name, raw, key, want string
		bad                  bool
	}{
		{"sole provider", `model_provider="openai"
[model_providers.lchuang]
base_url='https://relay.example/v1' # comment`, "model_providers\x00lchuang\x00base_url", "https://relay.example/v1", false},
		{"dotted quoted", `model_providers."relay.one".base_url="https://relay.example/prefix/v1"`, "model_providers\x00relay.one\x00base_url", "https://relay.example/prefix/v1", false},
		{"multiline unrelated", `description = """hello
[model_providers.evil]
base_url="https://evil.example/v1"
"""
args = [
 "a#b", # comment
 "c"
]
openai_base_url="https://relay.example/v1"`, "openai_base_url", "https://relay.example/v1", false},
		{"duplicate", `openai_base_url="https://a.example/v1"
openai_base_url="https://b.example/v1"`, "", "", true},
		{"inline provider", `model_providers={foo={base_url="https://a.example/v1", env_key="RELAY_KEY", http_headers={x="a,b"}}}`, "model_providers\x00foo\x00base_url", "https://a.example/v1", false},
		{"inline profile", `profiles={work={model_provider="foo"}}`, "profiles\x00work\x00model_provider", "foo", false},
		{"inline duplicate", `model_providers={foo={base_url="https://a.example/v1",base_url="https://b.example/v1"}}`, "", "", true},
		{"inline malformed", `model_providers={foo={base_url="https://a.example/v1",}}`, "", "", true},
		{"malformed", `openai_base_url="https://a.example/v1`, "", "", true},
		{"profile table", `profile="work"
[profiles.work]
model_provider='relay'`, "profiles\x00work\x00model_provider", "relay", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, e := parseCodex(tc.raw)
			if tc.bad {
				if e == nil {
					t.Fatal("accepted bad config")
				}
				return
			}
			if e != nil || m[tc.key] != tc.want {
				t.Fatalf("got %v %v", m, e)
			}
			if m["model_providers\x00evil\x00base_url"] != "" {
				t.Fatal("parsed value inside multiline string")
			}
		})
	}
}
func TestGatewayApprovalAndOverrides(t *testing.T) {
	root, b, c, _ := rootFixture(t, "https://relay.example/v1")
	_ = root
	t.Run("codex sole provider", func(t *testing.T) {
		ep, e := resolveEndpoint(b, c, "gemini", true)
		if e != nil || ep.ImageProvider != "lchuang" || ep.Key != "test-only-key" {
			t.Fatal("sole provider failed", e)
		}
		raw, _ := json.Marshal(ep)
		if bytes.Contains(raw, []byte("test-only-key")) {
			t.Fatal("secret in report")
		}
	})
	t.Run("rotated key", func(t *testing.T) {
		if e := os.WriteFile(b.AuthPath, []byte(`{"OPENAI_API_KEY":"rotated-test-key"}`), 0600); e != nil {
			t.Fatal(e)
		}
		ep, e := resolveEndpoint(b, c, "openai", true)
		if e != nil || ep.Key != "rotated-test-key" {
			t.Fatal("rotation not read", e)
		}
	})
	t.Run("custom key only without auth", func(t *testing.T) {
		x := b
		x.AuthPath = "nonexistent"
		y := c
		y.Gateway.APIKey = "independent-test-key"
		ep, e := resolveEndpoint(x, y, "openai", true)
		if e != nil || ep.Key != "independent-test-key" || ep.URL != "https://relay.example/v1" {
			t.Fatal(e)
		}
	})
	t.Run("new URL prevents leak", func(t *testing.T) {
		y := c
		y.Gateway.BaseURL = "https://other.example/v1"
		if _, e := resolveEndpoint(b, y, "openai", false); e == nil {
			t.Fatal("inherited key sent to different address")
		}
		y.Gateway.ReuseCodexKey = true
		if _, e := resolveEndpoint(b, y, "openai", true); e == nil {
			t.Fatal("unapproved address")
		}
	})
	t.Run("complete independent config", func(t *testing.T) {
		x := b
		x.AuthPath = "missing"
		x.ConfigPath = "missing"
		x.Approved = map[string]string{"gemini": "https://other.example/v1beta"}
		y := c
		y.Providers = map[string]Gateway{"gemini": {BaseURL: "https://other.example/v1beta", APIKey: "custom-test-key", AuthHeader: "x-goog-api-key"}}
		ep, e := resolveEndpoint(x, y, "gemini", true)
		if e != nil || ep.Key != "custom-test-key" || ep.Header != "x-goog-api-key" {
			t.Fatal(e)
		}
	})
	t.Run("codex URL changed", func(t *testing.T) {
		if e := os.WriteFile(b.ConfigPath, []byte(`openai_base_url="https://other.example/v1"`), 0600); e != nil {
			t.Fatal(e)
		}
		if _, e := resolveEndpoint(b, c, "openai", true); e == nil {
			t.Fatal("changed URL approved")
		}
	})
}
func TestUnsafeURLs(t *testing.T) {
	for _, v := range []string{"http://evil.example/v1", "https://user:pass@relay.example/v1", "https://relay.example/v1?secret=1", "https://relay.example/a/../v1", "https://relay.example/v2", "https://relay.example/%76%31"} {
		t.Run(v, func(t *testing.T) {
			if _, e := canonicalURL(v, false); e == nil {
				t.Fatal("unsafe accepted")
			}
		})
	}
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "10.0.0.1", "100.64.0.1", "192.0.2.1", "::1", "fc00::1", "::ffff:127.0.0.1", "2001:db8::1"} {
		if publicIP(netip.MustParseAddr(ip)) {
			t.Fatal("unsafe public IP", ip)
		}
	}
	if !publicIP(netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("public IP rejected")
	}
}
func TestDynamicPlans(t *testing.T) {
	root, b, c, r := rootFixture(t, "https://relay.example/v1")
	for _, tc := range []struct {
		model, protocol, path string
		known                 bool
	}{{"", "openai", "/v1/images/generations", true}, {"gpt-image-99-future", "openai", "/v1/images/generations", false}, {"gemini-nano-banana-3", "gemini", "/v1beta/models/gemini-nano-banana-3:generateContent", true}, {"gemini-nano-banana-99-future", "gemini", "/v1beta/models/gemini-nano-banana-99-future:generateContent", false}, {"gemini-99-image", "gemini", "/v1beta/models/gemini-99-image:generateContent", false}} {
		t.Run(tc.model, func(t *testing.T) {
			p, e := makePlan(root, b, c, r, Spec{Model: tc.model, Prompt: "测试海报"}, true)
			if e != nil || p.Protocol != tc.protocol || !strings.HasSuffix(p.URL, tc.path) || p.Known != tc.known {
				t.Fatal(p.Protocol, p.URL, e)
			}
			if tc.model != "" && p.Model != tc.model {
				t.Fatal("model changed")
			}
			if tc.model == "" && p.Model != defaultModel {
				t.Fatal("wrong default")
			}
			if bytes.Contains(p.Body, []byte("test-only-key")) {
				t.Fatal("key in request body")
			}
		})
	}
	if _, e := makePlan(root, b, c, r, Spec{Model: "gemini-text-only", Prompt: "test"}, true); e == nil {
		t.Fatal("text model auto-routed")
	}
	p, e := makePlan(root, b, c, r, Spec{Model: "gemini-nano-banana-3", Prompt: "test", Protocol: "openai", Family: "gemini"}, true)
	if e != nil || p.Family != "gemini" || p.Protocol != "openai" {
		t.Fatal(e)
	}
	if _, e = makePlan(root, b, c, r, Spec{Model: "gpt-image-99", Prompt: "test", Quality: "high"}, true); e == nil {
		t.Fatal("unknown advanced capability accepted")
	}
	if _, e = makePlan(root, b, c, r, Spec{Model: "gemini-2.5-flash-image", Prompt: "test", Resolution: "4K"}, true); e == nil {
		t.Fatal("legacy 4K accepted")
	}
	p, e = makePlan(root, b, c, r, Spec{Model: "gemini-nano-banana-3", Prompt: "test", Ratio: "9:16", Resolution: "8K"}, true)
	if e != nil || !bytes.Contains(p.Body, []byte(`"imageSize":"8K"`)) {
		t.Fatal(e)
	}
}
func TestImageIntegrity(t *testing.T) {
	b := fixturePNG(t, 128, 80, true)
	in, e := inspectImage(b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = inspectImage(b[:24]); e == nil {
		t.Fatal("truncated PNG accepted")
	}
	s := Spec{Format: "png", Resize: "pad"}
	out, a, e := processImage(in, s, RequestPlan{TargetWidth: 64, TargetHeight: 64, Ratio: "1:1"})
	if e != nil || a.Width != 64 || a.Height != 64 || !a.HasTransparency || len(out) == 0 {
		t.Fatal(a, e)
	}
	if _, _, e = processImage(in, s, RequestPlan{TargetWidth: 256, TargetHeight: 256}); e == nil {
		t.Fatal("unapproved upscale accepted")
	}
	s.AllowUpscale = true
	if _, a, e = processImage(in, s, RequestPlan{TargetWidth: 256, TargetHeight: 256}); e != nil || a.Width != 256 || !a.Transformed {
		t.Fatal(a, e)
	}
	s.Format = "jpeg"
	if _, a, e = processImage(in, s, RequestPlan{}); e != nil || a.Format != "jpeg" || a.HasTransparency {
		t.Fatal(a, e)
	}
}
func TestProtocolsExtract(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString(fixturePNG(t, 64, 64, false))
	for _, tc := range []struct{ proto, raw string }{{"openai", fmt.Sprintf(`{"data":[{"b64_json":%q}]}`, b64)}, {"gemini", fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"thought":true,"inlineData":{"mimeType":"image/png","data":"not-image"}},{"inline_data":{"mime_type":"image/png","data":%q}}]}}]}`, b64)}, {"openai-responses", fmt.Sprintf(`{"output":[{"type":"image_generation_call","result":%q}]}`, b64)}, {"gemini-interactions", fmt.Sprintf(`{"steps":[{"type":"model_output","content":[{"type":"image","data":%q}]}]}`, b64)}} {
		t.Run(tc.proto, func(t *testing.T) {
			s, e := imageSources([]byte(tc.raw), tc.proto)
			if e != nil || len(s) != 1 {
				t.Fatal(e)
			}
			b, e := sourceBytes(s[0], false)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = inspectImage(b); e != nil {
				t.Fatal(e)
			}
		})
	}
	if _, e := imageSources([]byte(`{"candidates":[{"content":{"parts":[{"text":"no image"}]}}]}`), "gemini"); e == nil {
		t.Fatal("text-only success")
	}
	if _, e := sourceBytes(ImageSource{URL: "https://example.invalid/test.png"}, false); e == nil {
		t.Fatal("unexpected URL fetch")
	}
}
func TestEndToEndThirtyRequestsAndResume(t *testing.T) {
	data := fixturePNG(t, 64, 64, false)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-only-key" {
			t.Error("bad request or key")
			w.WriteHeader(401)
			return
		}
		b, _ := io.ReadAll(r.Body)
		if !bytes.Contains(b, []byte("shared reference")) {
			t.Error("missing prompt")
		}
		w.Header().Set("x-request-id", "mock-123")
		if strings.Contains(r.URL.Path, "/models/") {
			fmt.Fprintf(w, `{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":%q}}]}}]}`, base64.StdEncoding.EncodeToString(data))
		} else {
			fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(data))
		}
	}))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	ref := filepath.Join(root, "reference.png")
	if e := os.WriteFile(ref, data, 0600); e != nil {
		t.Fatal(e)
	}
	var specs []Spec
	for i := 0; i < 30; i++ {
		s := Spec{Prompt: "shared reference test", Workflow: "product-detail", Images: []string{ref}}
		if i%2 == 1 {
			s.Model = "gemini-nano-banana-future-test"
		}
		specs = append(specs, s)
	}
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, specs)
	if e != nil {
		t.Fatal(e)
	}
	if count.Load() != 0 {
		t.Fatal("preflight sent network")
	}
	rep, e := runJob(root, dir, b, c, r, false, false)
	if e != nil || rep.Completed != 30 || count.Load() != 30 {
		t.Fatal(rep.Completed, count.Load(), e)
	}
	if m.Tasks[0].Spec.Images[0] != m.Tasks[1].Spec.Images[0] {
		t.Fatal("reference not shared")
	}
	if !rep.Tasks[29].State.Artifacts[0].Duplicate {
		t.Fatal("duplicate not reported")
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e != nil || count.Load() != 30 {
		t.Fatal("resume resent completed", e, count.Load())
	}
	p := filepath.Join(dir, filepath.FromSlash(rep.Tasks[0].State.Artifacts[0].File))
	if e = os.Remove(p); e != nil {
		t.Fatal(e)
	}
	if _, e = runJob(root, dir, b, c, r, true, false); e != nil || count.Load() != 30 {
		t.Fatal("local recovery sent request", e)
	}
	if _, e = os.Stat(p); e != nil {
		t.Fatal("missing recovered output")
	}
}
func TestHTTPFailureNoResend(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.WriteHeader(429)
		fmt.Fprint(w, "test-only-key")
	}))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "test"}, {Prompt: "second"}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e == nil {
		t.Fatal("429 succeeded")
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e == nil || count.Load() != 1 {
		t.Fatal("auto resend", count.Load(), e)
	}
	s, e := readState(dir, m.Tasks[0].ID)
	if e != nil || s.Status != "http_error" || strings.Contains(s.Error, "test-only-key") {
		t.Fatal(s, e)
	}
	s, e = readState(dir, m.Tasks[1].ID)
	if e != nil || s.Status != "pending" {
		t.Fatal(s, e)
	}
}
func TestInFlightAndRedirect(t *testing.T) {
	var targetCount, sourceCount atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCount.Add(1) }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sourceCount.Add(1)
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "test"}, {Prompt: "test2"}})
	if e != nil {
		t.Fatal(e)
	}
	if e = putState(dir, m.Tasks[0].ID, State{Status: "in_flight"}); e != nil {
		t.Fatal(e)
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e == nil || sourceCount.Load() != 0 {
		t.Fatal("in-flight auto retried")
	}
	if _, e = runJob(root, dir, b, c, r, false, true); e == nil || sourceCount.Load() != 1 || targetCount.Load() != 0 {
		t.Fatal("redirect or resend", sourceCount.Load(), targetCount.Load(), e)
	}
}
func TestPreflightFailureZeroRequests(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1) }))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	f := filepath.Join(root, "notdir")
	_ = os.WriteFile(f, []byte("x"), 0600)
	if _, _, e := createJob(root, f, b, c, r, []Spec{{Prompt: "test"}}); e == nil {
		t.Fatal("bad output accepted")
	}
	if _, _, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "ok"}, {Prompt: "bad", Images: []string{"missing"}}}); e == nil {
		t.Fatal("invalid reference accepted")
	}
	if count.Load() != 0 {
		t.Fatal("preflight requested")
	}
}

func TestRecoverUpscaleNoAdditionalPost(t *testing.T) {
	data := fixturePNG(t, 64, 64, false)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(data))
	}))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, _, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "test", Size: "128x128"}})
	if e != nil {
		t.Fatal(e)
	}
	rep, e := runJob(root, dir, b, c, r, false, false)
	if e == nil || rep.NeedsReview != 1 || count.Load() != 1 {
		t.Fatal(rep, e)
	}
	rep, e = runJob(root, dir, b, c, r, true, false, true)
	if e != nil || rep.Completed != 1 || count.Load() != 1 || rep.Tasks[0].State.Artifacts[0].Width != 128 {
		t.Fatal(rep, e)
	}
}
func TestConnectionInterrupted(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		h := w.(http.Hijacker)
		conn, _, e := h.Hijack()
		if e == nil {
			conn.Close()
		}
	}))
	defer server.Close()
	root, b, c, r := rootFixture(t, server.URL+"/v1")
	dir, m, e := createJob(root, filepath.Join(root, "out"), b, c, r, []Spec{{Prompt: "test"}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e == nil {
		t.Fatal("interruption accepted")
	}
	s, e := readState(dir, m.Tasks[0].ID)
	if e != nil || s.Status != "unknown" {
		t.Fatal(s, e)
	}
	if _, e = runJob(root, dir, b, c, r, false, false); e == nil || count.Load() != 1 {
		t.Fatal("unexpected resend", e, count.Load())
	}
}
