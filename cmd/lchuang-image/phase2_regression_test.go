package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestBatchBooleanPresenceInheritance(t *testing.T) {
	cases := []struct {
		name         string
		field        string
		batchDefault bool
		taskSet      bool
		taskValue    bool
		want         bool
	}{
		{"no_optimize true default task false", "no_optimize", true, true, false, false},
		{"no_optimize false default task true", "no_optimize", false, true, true, true},
		{"no_optimize true default task absent", "no_optimize", true, false, false, true},
		{"no_optimize false default task absent", "no_optimize", false, false, false, false},
		{"allow_upscale true default task false", "allow_upscale", true, true, false, false},
		{"allow_upscale false default task true", "allow_upscale", false, true, true, true},
		{"allow_upscale true default task absent", "allow_upscale", true, false, false, true},
		{"allow_upscale false default task absent", "allow_upscale", false, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			task := `{"prompt":"mock"`
			if tc.taskSet {
				task += fmt.Sprintf(`,"%s":%t`, tc.field, tc.taskValue)
			}
			raw := fmt.Sprintf(`{"defaults":{"%s":%t},"tasks":[%s]}`, tc.field, tc.batchDefault, task+"}")
			path := filepath.Join(t.TempDir(), "batch.json")
			if e := os.WriteFile(path, []byte(raw), 0600); e != nil {
				t.Fatal("write batch fixture")
			}
			specs, e := readBatch(path)
			if e != nil || len(specs) != 1 {
				t.Fatal("read batch fixture", e)
			}
			got := specs[0].NoOptimize
			if tc.field == "allow_upscale" {
				got = specs[0].AllowUpscale
			}
			if got != tc.want {
				t.Fatalf("effective %s=%t, want %t", tc.field, got, tc.want)
			}
		})
	}
}

func TestLoadLocalRejectsDuplicateJSONKeysWithoutSecrets(t *testing.T) {
	cases := []struct {
		name, raw string
		secrets   []string
	}{
		{
			name: "base_url",
			raw:  `{"gateway":{"base_url":"https://one.example/v1","base_url":"https://two.example/v1"}}`,
		},
		{
			name:    "api_key",
			raw:     `{"gateway":{"api_key":"first-virtual-secret","api_key":"second-virtual-secret"}}`,
			secrets: []string{"first-virtual-secret", "second-virtual-secret"},
		},
		{
			name: "model",
			raw:  `{"defaults":{"model":"gpt-image-2","model":"other-model"}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if e := os.WriteFile(filepath.Join(root, "config.local.json"), []byte(tc.raw), 0600); e != nil {
				t.Fatal("write config fixture")
			}
			_, e := loadLocal(root)
			if e == nil {
				t.Fatal("accepted duplicate JSON object key")
			}
			for _, secret := range tc.secrets {
				if strings.Contains(e.Error(), secret) {
					t.Fatal("configuration error exposed a credential")
				}
			}
		})
	}
}

func TestLoadLocalAcceptsNormalJSON(t *testing.T) {
	root := t.TempDir()
	raw := []byte(`{"gateway":{"base_url":"https://relay.example/v1","api_key":"virtual-test-secret"},"defaults":{"model":"gpt-image-2"}}`)
	if e := os.WriteFile(filepath.Join(root, "config.local.json"), raw, 0600); e != nil {
		t.Fatal("write config fixture")
	}
	c, e := loadLocal(root)
	if e != nil || c.Gateway.BaseURL != "https://relay.example/v1" || c.Gateway.APIKey != "virtual-test-secret" || c.Defaults.Model != "gpt-image-2" {
		t.Fatal("normal config was not loaded")
	}
}

func TestLoadLocalConcurrentReads(t *testing.T) {
	root := t.TempDir()
	raw := []byte(`{"gateway":{"base_url":"https://relay.example/v1","api_key":"concurrent-virtual-secret"},"defaults":{"model":"gpt-image-2"}}`)
	if e := os.WriteFile(filepath.Join(root, "config.local.json"), raw, 0600); e != nil {
		t.Fatal("write config fixture")
	}
	const workers, readsPerWorker = 12, 20
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < readsPerWorker; j++ {
				c, e := loadLocal(root)
				if e != nil || c.Defaults.Model != "gpt-image-2" || c.Gateway.BaseURL != "https://relay.example/v1" {
					errCh <- errors.New("concurrent config read returned invalid data")
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}
}

func TestBatchUpscaleRespectsExplicitFalseAndTrue(t *testing.T) {
	for _, tc := range []struct {
		name         string
		batchDefault bool
		taskValue    bool
	}{
		{"false forbids local upscale", true, false},
		{"true permits configured local upscale", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fixturePNG(t, 64, 64, false)
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(data))
			}))
			defer server.Close()
			root, b, c, registry := rootFixture(t, server.URL+"/v1")
			path := filepath.Join(root, "batch.json")
			raw := fmt.Sprintf(`{"defaults":{"allow_upscale":%t},"tasks":[{"prompt":"mock","size":"128x128","allow_upscale":%t}]}`, tc.batchDefault, tc.taskValue)
			if e := os.WriteFile(path, []byte(raw), 0600); e != nil {
				t.Fatal("write batch fixture")
			}
			specs, e := readBatch(path)
			if e != nil || len(specs) != 1 || specs[0].AllowUpscale != tc.taskValue {
				t.Fatal("batch boolean merge failed", e)
			}
			dir, manifest, e := createJob(root, filepath.Join(root, "out"), b, c, registry, specs)
			if e != nil {
				t.Fatal("create mock job", e)
			}
			report, runErr := runJob(root, dir, b, c, registry, false, false)
			state, e := readState(dir, manifest.Tasks[0].ID)
			if e != nil || count.Load() != 1 || len(state.Artifacts) != 1 {
				t.Fatal("mock task state incomplete", e)
			}
			artifact := state.Artifacts[0]
			if artifact.NativeWidth != 64 || artifact.NativeHeight != 64 {
				t.Fatal("native dimensions were not preserved")
			}
			nativePath := filepath.Join(dir, filepath.FromSlash(manifest.Tasks[0].ID), "native-01.png")
			native, e := os.ReadFile(nativePath)
			if e != nil {
				t.Fatal("native response image was not retained")
			}
			input, e := inspectImage(native)
			if e != nil || input.Width != 64 || input.Height != 64 {
				t.Fatal("native image dimensions changed")
			}
			if tc.taskValue {
				if runErr != nil || report.Completed != 1 || state.Status != "completed" || artifact.Width != 128 || artifact.Height != 128 || !artifact.Transformed {
					t.Fatal("explicit allow_upscale=true was not applied")
				}
				if !strings.Contains(strings.Join(artifact.Warnings, " "), "not native model resolution") {
					t.Fatal("upscaled pixels were not labeled non-native")
				}
				final, e := os.ReadFile(filepath.Join(dir, filepath.FromSlash(artifact.File)))
				if e != nil {
					t.Fatal("upscaled final image was not saved")
				}
				finalImage, e := inspectImage(final)
				if e != nil || finalImage.Width != 128 || finalImage.Height != 128 {
					t.Fatal("configured upscaled output has wrong dimensions")
				}
			} else {
				if runErr == nil || report.NeedsReview != 1 || state.Status != "needs_review" || artifact.Width != 64 || artifact.Height != 64 || artifact.Transformed {
					t.Fatal("explicit allow_upscale=false did not preserve the native result")
				}
				if !strings.Contains(state.Error, "exact target would require upscaling") {
					t.Fatal("unmet target resolution was not reported")
				}
			}
			if _, e := os.Stat(rawPath(dir, manifest.Tasks[0].ID)); e != nil {
				t.Fatal("raw response was not retained")
			}
		})
	}
}

func TestInterruptedAfterResponseCommitPreservesRawAndNativeImage(t *testing.T) {
	data := fixturePNG(t, 64, 64, false)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(data))
	}))
	defer server.Close()
	root, b, c, registry := rootFixture(t, server.URL+"/v1")
	dir, manifest, e := createJob(root, filepath.Join(root, "out"), b, c, registry, []Spec{{Prompt: "mock interruption"}})
	if e != nil {
		t.Fatal("create mock job", e)
	}
	task := manifest.Tasks[0]
	if e = receive(dir, task.ID, task.Plan, c.Defaults.Timeout); e != nil {
		t.Fatal("receive mock response", e)
	}
	state, e := readState(dir, task.ID)
	if e != nil || state.Status != "received" {
		t.Fatal("received state was not persisted", e)
	}
	rawBefore, e := os.ReadFile(rawPath(dir, task.ID))
	if e != nil || len(rawBefore) == 0 {
		t.Fatal("raw response was not committed before simulated interruption")
	}
	// Restart at the durable receive boundary, before image recovery starts.
	report, e := runJob(root, dir, b, c, registry, true, false)
	if e != nil || report.Completed != 1 || count.Load() != 1 {
		t.Fatal("recovery resent or failed the request", e)
	}
	state, e = readState(dir, task.ID)
	if e != nil || state.Status != "completed" || len(state.Artifacts) != 1 {
		t.Fatal("recovered task state is invalid", e)
	}
	rawAfter, e := os.ReadFile(rawPath(dir, task.ID))
	if e != nil || digest(rawBefore) != digest(rawAfter) {
		t.Fatal("raw response changed or was removed")
	}
	native, e := os.ReadFile(filepath.Join(dir, filepath.FromSlash(state.Artifacts[0].File)))
	if e != nil {
		t.Fatal("recovered native image is missing")
	}
	image, e := inspectImage(native)
	if e != nil || image.Width != 64 || image.Height != 64 {
		t.Fatal("recovered original image dimensions are invalid")
	}
}
