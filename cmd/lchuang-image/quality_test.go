package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestHumanQualityReviewDefaultsAndBindsToImageHash(t *testing.T) {
	server, calls := mockImages(t, 64, 64)
	root, binding, config, registry := rootFixture(t, server.URL+"/v1")
	dir, manifest := mustJob(t, root, binding, config, registry, Spec{Prompt: "review fixture", Size: "64x64"})
	if _, err := runJob(root, dir, binding, config, registry, false, false); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected one isolated mock request, got %d", calls.Load())
	}
	readQuality := func() QualityReport {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "quality-report.json"))
		var report QualityReport
		if err != nil || strictJSON(data, &report) != nil {
			t.Fatalf("quality report unavailable: %v", err)
		}
		return report
	}
	initial := readQuality()
	if initial.Status != "needs_review" || initial.NeedsReview != 1 || initial.Tasks[0].ReviewStatus != "not_assessed" {
		t.Fatalf("machine checks were treated as visual approval: %+v", initial)
	}

	scores := map[string]int{}
	for _, name := range qualityCriterionNames {
		scores[name] = qualityPassMinScore
	}
	reviewPath := filepath.Join(root, "review.json")
	writeReview := func(review QualityReview) {
		t.Helper()
		data, err := json.Marshal(review)
		if err != nil {
			t.Fatal(err)
		}
		writeTest(t, reviewPath, data)
	}
	writeReview(QualityReview{Reviewer: "offline reviewer", Status: "pass", Criteria: scores})
	if err := execute([]string{"review", "--job", dir, "--task", manifest.Tasks[0].ID, "--review-file", reviewPath}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("review submitted another request: %d", calls.Load())
	}
	passed := readQuality()
	if passed.Status != "pass" || passed.NeedsReview != 0 || passed.Tasks[0].Reviewer != "offline reviewer" {
		t.Fatalf("human review not reflected in report: %+v", passed)
	}

	belowThreshold := map[string]int{}
	for key, value := range scores {
		belowThreshold[key] = value
	}
	belowThreshold["identity_consistency"] = qualityPassMinScore - 1
	writeReview(QualityReview{Reviewer: "offline reviewer", Status: "pass", Criteria: belowThreshold})
	if err := execute([]string{"review", "--job", dir, "--task", manifest.Tasks[0].ID, "--review-file", reviewPath}); err == nil {
		t.Fatal("below-threshold review accepted as pass")
	}
	if got := readQuality(); got.Status != "pass" {
		t.Fatalf("rejected review replaced the prior approval: %+v", got)
	}

	writeReview(QualityReview{Reviewer: "offline reviewer", Status: "needs_review", Notes: "inspect product edge", Criteria: map[string]int{"identity_consistency": 6}})
	if err := execute([]string{"review", "--job", dir, "--task", manifest.Tasks[0].ID, "--review-file", reviewPath}); err != nil {
		t.Fatal(err)
	}
	history, err := os.ReadDir(filepath.Join(dir, manifest.Tasks[0].ID, "quality-reviews"))
	if err != nil || len(history) != 1 {
		t.Fatalf("prior review was not retained: %d %v", len(history), err)
	}
	if got := readQuality(); got.Status != "needs_review" || got.Tasks[0].ReviewStatus != "needs_review" {
		t.Fatalf("explicit concern did not remain open: %+v", got)
	}

	state, err := readState(dir, manifest.Tasks[0].ID)
	if err != nil || len(state.Artifacts) != 1 {
		t.Fatal(err)
	}
	artifactPath := filepath.Join(dir, filepath.FromSlash(state.Artifacts[0].File))
	artifact, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifactPath, append(artifact, 0), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := reportJob(dir, manifest); err != nil {
		t.Fatal(err)
	}
	stale := readQuality()
	if stale.Status != "needs_review" || stale.Tasks[0].ReviewStatus != "stale_review" {
		t.Fatalf("review remained current after artifact hash changed: %+v", stale)
	}
	if calls.Load() != 1 {
		t.Fatalf("hash review recovery sent another request: %d", calls.Load())
	}
}

func TestQualityPassRequiresCompleteThreshold(t *testing.T) {
	if err := validateQualityReview(QualityReview{Reviewer: "reviewer", Status: "pass", Criteria: map[string]int{"composition": 10}}); err == nil {
		t.Fatal("incomplete passing review accepted")
	}
	scores := map[string]int{}
	for _, name := range qualityCriterionNames {
		scores[name] = 8
	}
	scores["identity_consistency"] = 7
	if err := validateQualityReview(QualityReview{Reviewer: "reviewer", Status: "pass", Criteria: scores}); err == nil {
		t.Fatal("below-threshold passing review accepted")
	}
}

func TestWebPIsLocalDeliveryFormatForGeminiInteractions(t *testing.T) {
	if got := modelOutputFormat("webp"); got != "png" {
		t.Fatalf("Gemini Interactions request format = %q, want png", got)
	}
	if got := modelOutputFormat("jpeg"); got != "jpeg" {
		t.Fatalf("JPEG request format changed: %q", got)
	}
}
