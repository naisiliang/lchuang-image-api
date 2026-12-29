package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const qualityPassMinScore = 8

var qualityCriterionNames = []string{
	"composition",
	"subject_clarity",
	"lighting",
	"material_realism",
	"color_harmony",
	"commercial_quality",
	"prompt_adherence",
	"identity_consistency",
	"ecommerce_use",
}

type QualityImage struct {
	File   string `json:"file"`
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	SHA256 string `json:"sha256"`
}

type QualityCriterion struct {
	Score  *int   `json:"score"`
	Status string `json:"status"`
}

type QualityTask struct {
	ID            string                      `json:"id"`
	DeliveryState string                      `json:"delivery_state"`
	ReviewStatus  string                      `json:"review_status"`
	Reviewer      string                      `json:"reviewer,omitempty"`
	ReviewedAt    string                      `json:"reviewed_at,omitempty"`
	Notes         string                      `json:"notes,omitempty"`
	NeedsReview   bool                        `json:"needs_review"`
	Reasons       []string                    `json:"reasons"`
	Images        []QualityImage              `json:"images,omitempty"`
	Criteria      map[string]QualityCriterion `json:"criteria"`
}

type QualityReport struct {
	SchemaVersion int           `json:"schema_version"`
	JobID         string        `json:"job_id"`
	Generated     string        `json:"generated"`
	Status        string        `json:"status"`
	PassMinScore  int           `json:"pass_min_score"`
	NeedsReview   int           `json:"needs_review"`
	Tasks         []QualityTask `json:"tasks"`
}

type QualityReview struct {
	Reviewer   string         `json:"reviewer"`
	Status     string         `json:"status"`
	Notes      string         `json:"notes,omitempty"`
	Criteria   map[string]int `json:"criteria"`
	Artifacts  []QualityImage `json:"artifacts,omitempty"`
	ReviewedAt string         `json:"reviewed_at,omitempty"`
}

func validateQualityReview(review QualityReview) error {
	if strings.TrimSpace(review.Reviewer) == "" || len(review.Reviewer) > 120 || strings.ContainsAny(review.Reviewer, "\r\n\x00") {
		return errors.New("reviewer must be a non-empty single-line name up to 120 bytes")
	}
	if review.Status != "pass" && review.Status != "needs_review" {
		return errors.New("review status must be pass or needs_review")
	}
	if len(review.Notes) > 4000 {
		return errors.New("review notes exceed 4000 bytes")
	}
	for name, score := range review.Criteria {
		if !has(qualityCriterionNames, name) || score < 1 || score > 10 {
			return errors.New("review criteria must use known names and scores from 1 to 10")
		}
	}
	if review.Status == "pass" && len(review.Criteria) != len(qualityCriterionNames) {
		return errors.New("pass requires a 1..10 score for every visual review criterion")
	}
	if review.Status == "pass" {
		for _, score := range review.Criteria {
			if score < qualityPassMinScore {
				return fmt.Errorf("pass requires every visual review score to be at least %d", qualityPassMinScore)
			}
		}
	}
	return nil
}

func saveQualityReview(dir, id string, review QualityReview) error {
	if err := validateQualityReview(review); err != nil {
		return err
	}
	state, err := readState(dir, id)
	if err != nil || state.Status != "completed" || len(state.Artifacts) == 0 {
		return errors.New("visual review requires completed, hash-verified image artifacts")
	}
	review.Artifacts = nil
	for _, artifact := range state.Artifacts {
		if !validArtifact(dir, id, artifact) {
			return errors.New("visual review requires completed, hash-verified image artifacts")
		}
		review.Artifacts = append(review.Artifacts, QualityImage{
			File: artifact.File, Format: artifact.Format, Width: artifact.Width, Height: artifact.Height, SHA256: artifact.SHA256,
		})
	}
	review.ReviewedAt = timeNow()
	taskDir := filepath.Join(dir, id)
	latest := filepath.Join(taskDir, "quality-review.json")
	if _, err := os.Lstat(latest); err == nil {
		history := filepath.Join(taskDir, "quality-reviews")
		entries, readErr := os.ReadDir(history)
		if readErr != nil && !os.IsNotExist(readErr) {
			return errors.New("cannot inspect visual review history")
		}
		count := 0
		for _, entry := range entries {
			if strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
				count++
			}
		}
		if count >= 20 {
			return errors.New("visual review history reached its 20-entry limit; archive it manually")
		}
		old, readErr := readLimited(latest, 16<<10)
		if readErr != nil {
			return errors.New("existing visual review cannot be archived")
		}
		name := "quality-review-" + time.Now().UTC().Format("20060102T150405.000000000Z") + "-" + randomID() + ".json"
		if err := writeAtomic(filepath.Join(history, name), old); err != nil {
			return errors.New("existing visual review could not be preserved")
		}
	}
	if err := writeJSON(latest, review); err != nil {
		return errors.New("visual review could not be saved")
	}
	return nil
}

func makeQualityReport(dir string, manifest Manifest, job JobReport) QualityReport {
	report := QualityReport{
		SchemaVersion: 1,
		JobID:         manifest.JobID,
		Generated:     timeNow(),
		Status:        "needs_review",
		PassMinScore:  qualityPassMinScore,
	}
	for _, task := range job.Tasks {
		item := QualityTask{
			ID: task.ID, DeliveryState: task.State.Status, ReviewStatus: "not_assessed", NeedsReview: true,
			Criteria: map[string]QualityCriterion{},
		}
		for _, name := range qualityCriterionNames {
			item.Criteria[name] = QualityCriterion{Status: "not_assessed"}
		}
		if task.State.Status != "completed" {
			item.Reasons = append(item.Reasons, "delivery state is not completed")
		}
		for _, artifact := range task.State.Artifacts {
			if validArtifact(dir, task.ID, artifact) {
				item.Images = append(item.Images, QualityImage{
					File: artifact.File, Format: artifact.Format, Width: artifact.Width, Height: artifact.Height, SHA256: artifact.SHA256,
				})
			}
		}
		if len(item.Images) == 0 {
			item.Reasons = append(item.Reasons, "no fully verified image artifact is available")
		}
		raw, err := readLimited(filepath.Join(dir, task.ID, "quality-review.json"), 16<<10)
		if err == nil {
			var review QualityReview
			if strictJSON(raw, &review) != nil || validateQualityReview(review) != nil {
				item.ReviewStatus = "invalid_review"
				item.Reasons = append(item.Reasons, "saved visual review is invalid")
			} else {
				item.Reviewer = review.Reviewer
				item.ReviewedAt = review.ReviewedAt
				item.Notes = review.Notes
				if !sameReviewedImages(review.Artifacts, item.Images) {
					item.ReviewStatus = "stale_review"
					item.Reasons = []string{"reviewed image hashes do not match current verified artifacts"}
				} else {
					item.ReviewStatus = review.Status
					for name, score := range review.Criteria {
						value := score
						item.Criteria[name] = QualityCriterion{Score: &value, Status: "scored"}
					}
					item.NeedsReview = review.Status != "pass" || task.State.Status != "completed" || len(item.Images) == 0
					if review.Status == "needs_review" {
						item.Reasons = append(item.Reasons, "human reviewer marked this task needs_review")
					}
				}
			}
		} else if !os.IsNotExist(err) {
			item.ReviewStatus = "invalid_review"
			item.Reasons = append(item.Reasons, "saved visual review cannot be read")
		} else {
			item.Reasons = append(item.Reasons, "manual visual review has not been recorded")
		}
		if item.NeedsReview {
			report.NeedsReview++
		}
		report.Tasks = append(report.Tasks, item)
	}
	if report.NeedsReview == 0 {
		report.Status = "pass"
	}
	return report
}

func sameReviewedImages(reviewed, current []QualityImage) bool {
	if len(reviewed) == 0 || len(reviewed) != len(current) {
		return false
	}
	for i := range reviewed {
		if reviewed[i].File != current[i].File || reviewed[i].Format != current[i].Format || reviewed[i].Width != current[i].Width || reviewed[i].Height != current[i].Height || reviewed[i].SHA256 != current[i].SHA256 {
			return false
		}
	}
	return true
}

func reviewCommand(args []string) error {
	f := flag.NewFlagSet("review", flag.ContinueOnError)
	job := f.String("job", "", "job directory")
	taskID := f.String("task", "", "task ID")
	reviewFile := f.String("review-file", "", "UTF-8 human visual review JSON")
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *job == "" || *taskID == "" || *reviewFile == "" {
		return errors.New("--job, --task and --review-file are required")
	}
	jobPath, err := filepath.Abs(*job)
	if err != nil {
		return errors.New("invalid job path")
	}
	unlock, err := lockJob(jobPath)
	if err != nil {
		return err
	}
	defer unlock()
	manifest, err := loadJob(jobPath)
	if err != nil {
		return err
	}
	var target *Task
	for i := range manifest.Tasks {
		if manifest.Tasks[i].ID == *taskID {
			target = &manifest.Tasks[i]
			break
		}
	}
	if target == nil {
		return errors.New("task ID is not present in job manifest")
	}
	state, err := readState(jobPath, target.ID)
	if err != nil || effectiveState(jobPath, *target, state).Status != "completed" {
		return errors.New("human visual review requires completed, hash-verified image artifacts")
	}
	raw, err := readLimited(*reviewFile, 16<<10)
	if err != nil {
		return errors.New("review JSON unavailable or too large")
	}
	var review QualityReview
	if err := strictJSON(raw, &review); err != nil {
		return errors.New("invalid review JSON")
	}
	if err := saveQualityReview(jobPath, target.ID, review); err != nil {
		return err
	}
	if _, err := reportJob(jobPath, manifest); err != nil {
		return err
	}
	var quality QualityReport
	qualityBytes, err := readLimited(filepath.Join(jobPath, "quality-report.json"), 4<<20)
	if err != nil {
		return errors.New("quality report could not be read")
	}
	if err := strictJSON(qualityBytes, &quality); err != nil {
		return err
	}
	printJSON(quality)
	return nil
}
