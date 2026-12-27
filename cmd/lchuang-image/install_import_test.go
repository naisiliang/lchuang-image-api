package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Uses the exact CLI contract invoked by the PowerShell installer. A broken
// staged config cannot override the explicitly selected independent source.
func TestInstallerExplicitConfigImport(t *testing.T) {
	root, b, _, _ := rootFixture(t, "https://relay.example/v1")
	if err := os.RemoveAll(filepath.Dir(b.ConfigPath)); err != nil {
		t.Fatal(err)
	}
	sourceDir := filepath.Join(t.TempDir(), "independent config 配置")
	if err := os.MkdirAll(sourceDir, 0700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "user config.json")
	key := "offline-import-test-only"
	config := []byte("\xef\xbb\xbf" + `{"gateway":{"base_url":"https://independent.invalid/v1","api_key":"offline-import-test-only"}}` + "\r\n")
	writeTest(t, source, config)
	local := filepath.Join(root, "config.local.json")
	previous := []byte(`{"defaults":{"format":"jpeg"}}`)
	writeTest(t, local, previous)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cli := func(args ...string) ([]byte, error) {
		cmd := exec.Command(self, append([]string{"-test.run=^TestRC2CLIHelper$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "LCHUANG_RC2_CLI_HELPER=1", "GORACE=atexit_sleep_ms=0")
		out, err := cmd.CombinedOutput()
		if bytes.Contains(out, []byte(key)) {
			t.Fatal("credential disclosed")
		}
		return out, err
	}
	args := []string{"bind", "--skill-dir", root, "--config", b.ConfigPath, "--auth", b.AuthPath, "--yes"}
	for _, bad := range []string{"", filepath.Join(sourceDir, "missing.json")} {
		if _, err = cli(append(append([]string{}, args...), "--local-config", bad)...); err == nil {
			t.Fatal("invalid explicit source accepted")
		}
		if saved, e := os.ReadFile(local); e != nil || !bytes.Equal(saved, previous) {
			t.Fatal("invalid source changed local config", e)
		}
	}
	invalid := filepath.Join(sourceDir, "invalid.json")
	writeTest(t, invalid, []byte(`{"gateway":{"base_url":"https://a.invalid/v1","base_url":"https://b.invalid/v1","api_key":"offline-import-test-only"}}`))
	if _, err = cli(append(append([]string{}, args...), "--local-config", invalid)...); err == nil {
		t.Fatal("duplicate source accepted")
	}
	if saved, e := os.ReadFile(local); e != nil || !bytes.Equal(saved, previous) {
		t.Fatal("invalid JSON changed local config", e)
	}
	// Unapproved import must leave both files unchanged.
	bindingPath := filepath.Join(root, "config-paths.json")
	before, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = cli(append(append([]string{}, args[:len(args)-1]...), "--local-config", source)...); err == nil {
		t.Fatal("unapproved import accepted")
	}
	if saved, e := os.ReadFile(local); e != nil || !bytes.Equal(saved, previous) {
		t.Fatal("unapproved import changed local config", e)
	}
	if saved, e := os.ReadFile(bindingPath); e != nil || !bytes.Equal(saved, before) {
		t.Fatal("unapproved import changed binding", e)
	}
	out, err := cli(append(append([]string{}, args...), "--local-config", source)...)
	if err != nil || !bytes.Contains(out, []byte("CONFIG_IMPORT: validated")) || !bytes.Contains(out, []byte("BIND: PASS")) {
		t.Fatal("explicit bind failed", err)
	}
	if saved, e := os.ReadFile(local); e != nil || !bytes.Equal(saved, config) {
		t.Fatal("import bytes differ", e)
	}
	if saved, e := os.ReadFile(source); e != nil || !bytes.Equal(saved, config) {
		t.Fatal("source changed", e)
	}
	out, err = cli("doctor", "--skill-dir", root)
	if err != nil {
		t.Fatal("doctor after import failed", err)
	}
	var report struct {
		Status   string     `json:"status"`
		Network  bool       `json:"network_request"`
		Gateways []Endpoint `json:"gateways"`
	}
	if err = json.Unmarshal(out, &report); err != nil || report.Status != "PASS" || report.Network || len(report.Gateways) != 2 {
		t.Fatal("invalid doctor response", err)
	}
	for _, ep := range report.Gateways {
		if ep.URL != "https://independent.invalid/v1" || ep.Source != "Skill config.local.json" || ep.KeySource != "Skill config.local.json" || !ep.Approved {
			t.Fatal("unexpected gateway")
		}
	}
	// Rebind to the imported file itself, as happens during a later upgrade.
	if _, err = cli(append(append([]string{}, args...), "--local-config", local)...); err != nil {
		t.Fatal("rebind from local file failed", err)
	}
	if saved, e := os.ReadFile(local); e != nil || !bytes.Equal(saved, config) {
		t.Fatal("rebind changed bytes", e)
	}
}
