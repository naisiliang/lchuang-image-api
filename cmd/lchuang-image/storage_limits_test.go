package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOutputRootRetentionLimitAndCreationLock(t *testing.T) {
	server, calls := mockImages(t, 64, 64)
	root, binding, config, registry := rootFixture(t, server.URL+"/v1")
	output := filepath.Join(root, "saved-jobs")
	if err := os.Mkdir(output, 0700); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockOutputRoot(output)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockOutputRoot(output); err == nil {
		t.Fatal("concurrent output-root creation lock accepted")
	}
	unlock()
	if err := unlockOutputRoot(output); err == nil {
		t.Fatal("removed output-root lock was reported as present")
	}
	for i := 0; i < maxStoredJobsPerRoot; i++ {
		jobDir := filepath.Join(output, fmt.Sprintf("job-%03d", i))
		if err := os.Mkdir(jobDir, 0700); err != nil {
			t.Fatal(err)
		}
		writeTest(t, filepath.Join(jobDir, "manifest.json"), []byte("{}"))
	}
	if count, err := countStoredJobs(output); err != nil || count != maxStoredJobsPerRoot {
		t.Fatalf("stored job count = %d, %v", count, err)
	}
	if _, _, err := createJob(root, output, binding, config, registry, []Spec{{Prompt: "must not start"}}); err == nil || !strings.Contains(err.Error(), "retention limit") {
		t.Fatalf("retention limit was not enforced: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("retention preflight sent %d requests", calls.Load())
	}
	if count, err := countStoredJobs(output); err != nil || count != maxStoredJobsPerRoot {
		t.Fatalf("retention check removed history: %d %v", count, err)
	}
}

func TestJobOutputBudgetIsBoundedWithoutDeletingEvidence(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "retained.txt")
	if err := os.WriteFile(file, []byte("12345"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkJobBudget(dir, maxJobOutputBytes-4); err == nil {
		t.Fatal("budget accepted data above the job limit")
	}
	if err := checkJobBudget(dir, maxJobOutputBytes-5); err != nil {
		t.Fatalf("budget rejected an exact-boundary write: %v", err)
	}
	if err := checkJobFileBudget(dir, filepath.Join(dir, "new.txt"), maxJobOutputBytes); err == nil {
		t.Fatal("oversized new output budget accepted")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "12345" {
		t.Fatal("budget check removed existing evidence", err)
	}
}
