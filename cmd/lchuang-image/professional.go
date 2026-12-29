package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// These commands are deliberately offline. They never call discovery, receive,
// recovery or a remote image URL. Audit holds the existing job lock so it cannot
// inspect a half-written state while an executor is running.
func professionalCommand(cmd string, args []string) error {
	f := flag.NewFlagSet(cmd, flag.ContinueOnError)
	root := f.String("skill-dir", skillRoot(), "installed skill directory")
	var job, plan, model, family, protocol string
	var noRetry bool
	switch cmd {
	case "audit":
		f.StringVar(&job, "job", "", "existing job directory")
	case "batch-plan":
		f.StringVar(&plan, "plan", "", "batch JSON to validate without sending")
		f.BoolVar(&noRetry, "no-retry", false, "preview without automatic retries")
	case "capabilities":
		f.StringVar(&model, "model", defaultModel, "exact model ID")
		f.StringVar(&family, "family", "", "family for custom alias")
		f.StringVar(&protocol, "protocol", "", "protocol for custom alias")
	}
	if e := f.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return nil
		}
		return e
	}
	if f.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if cmd == "audit" {
		if job == "" {
			return errors.New("--job required")
		}
		rep, e := auditJob(job)
		if e != nil {
			return e
		}
		printJSON(rep)
		if rep.Status != "PASS" {
			return errors.New("technical audit requires review; no request sent")
		}
		return nil
	}
	r, e := loadRegistry(*root)
	if e != nil {
		return e
	}
	if cmd == "capabilities" {
		c, known, e := modelCapability(r, Spec{Model: model, Family: family, Protocol: protocol})
		if e != nil {
			return e
		}
		printJSON(map[string]any{"model": model, "registry_entry": known, "capability": c, "gateway_availability": "not_verified", "network_request": false, "note": "Local profile only; not proof of gateway support or native output."})
		return nil
	}
	if plan == "" {
		return errors.New("--plan required")
	}
	b, e := loadBinding(*root)
	if e != nil {
		return e
	}
	c, e := loadLocal(*root)
	if e != nil {
		return e
	}
	specs, e := readBatch(plan)
	if e != nil {
		return e
	}
	rep, e := previewBatch(*root, b, c, r, specs)
	if e != nil {
		return e
	}
	if noRetry { rep.MaxRequests = rep.PlannedRequests }
	printJSON(rep)
	return nil
}

type BatchPreviewItem struct {
	Name           string      `json:"name"`
	ReferenceCount int         `json:"reference_count"`
	Workflow       string      `json:"workflow,omitempty"`
	Optimize       bool        `json:"optimize"`
	AllowUpscale   bool        `json:"allow_upscale"`
	Plan           RequestPlan `json:"plan"`
}
type BatchPreview struct {
	NetworkRequest  bool               `json:"network_request"`
	PlannedRequests int                `json:"planned_requests"`
	MaxRequests int `json:"max_requests"`
	Tasks           []BatchPreviewItem `json:"tasks"`
}

func previewBatch(root string, b Binding, c LocalConfig, r Registry, specs []Spec) (BatchPreview, error) {
	rep := BatchPreview{}
	if len(specs) < 1 || len(specs) > maxTasks {
		return rep, errors.New("batch must contain 1..100 tasks")
	}
	for i, s := range specs {
		if s.Name == "" {
			s.Name = fmt.Sprintf("image-%02d", i+1)
		}
		if !safeName.MatchString(s.Name) {
			return BatchPreview{}, fmt.Errorf("task %d: invalid name", i+1)
		}
		p, e := makePlan(root, b, c, r, s, true)
		if e != nil {
			return BatchPreview{}, fmt.Errorf("task %d preflight: %w", i+1, e)
		}
		p.Body = nil
		p.Endpoint = Endpoint{}
		p.Spec = Spec{}
		rep.Tasks = append(rep.Tasks, BatchPreviewItem{s.Name, len(s.Images), s.Workflow, !s.NoOptimize, s.AllowUpscale, p})
	}
	rep.PlannedRequests = len(rep.Tasks)
	rep.MaxRequests = rep.PlannedRequests * maxGenerationAttempts
	return rep, nil
}

type AuditItem struct {
	ID             string      `json:"id"`
	RecordedStatus string      `json:"recorded_status"`
	Issues         []string    `json:"issues,omitempty"`
	Warnings       []string    `json:"warnings,omitempty"`
	Files          []AuditFile `json:"files,omitempty"`
}
type AuditFile struct {
	File        string   `json:"file"`
	SHA256      string   `json:"sha256,omitempty"`
	Format      string   `json:"format,omitempty"`
	Width       int      `json:"width,omitempty"`
	Height      int      `json:"height,omitempty"`
	Issues      []string `json:"issues,omitempty"`
	DuplicateOf string   `json:"duplicate_of,omitempty"`
}
type TechnicalAudit struct {
	Status         string      `json:"status"`
	NetworkRequest bool        `json:"network_request"`
	VisualReview   string      `json:"visual_review"`
	Tasks          []AuditItem `json:"tasks"`
}

// Resolve before reading and reject files escaping the selected job. The job
// must be trusted and not concurrently modified outside the executor lock.
func auditFile(root, rel string, limit int64) ([]byte, error) {
	if filepath.IsAbs(rel) || strings.Contains(rel, "\\") || strings.Contains(rel, ":") || strings.Contains(rel, "..") {
		return nil, errors.New("invalid audit file path")
	}
	p := filepath.Join(root, filepath.FromSlash(rel))
	resolved, e := filepath.EvalSymlinks(p)
	if e != nil {
		return nil, e
	}
	within, e := filepath.Rel(root, resolved)
	if e != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) || filepath.IsAbs(within) {
		return nil, errors.New("audit path escapes job")
	}
	info, e := os.Stat(resolved)
	if e != nil || !info.Mode().IsRegular() {
		return nil, errors.New("audit file not regular")
	}
	return readLimited(resolved, limit)
}
func auditJob(dir string) (TechnicalAudit, error) {
	rep := TechnicalAudit{Status: "PASS", VisualReview: "not_performed"}
	root, e := filepath.Abs(dir)
	if e != nil {
		return rep, e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return rep, e
	}
	unlock, e := lockJob(root)
	if e != nil {
		return rep, e
	}
	defer unlock()
	raw, e := auditFile(root, "manifest.json", 16<<20)
	if e != nil {
		return rep, errors.New("cannot read audit manifest")
	}
	var m Manifest
	if e = strictJSON(raw, &m); e != nil {
		return rep, errors.New("invalid audit manifest")
	}
	if (m.SchemaVersion != jobSchemaVersion && !(m.SchemaVersion == 0 && m.Version == "3.0.0-rc.1")) || len(m.Tasks) < 1 || len(m.Tasks) > maxTasks {
		return rep, errors.New("unsupported job schema or task count")
	}
	seen := map[string]string{}
	for i, t := range m.Tasks {
		if !safeName.MatchString(t.Spec.Name) || t.ID != fmt.Sprintf("%03d-%s", i+1, t.Spec.Name) {
			return rep, errors.New("invalid job task ID")
		}
		item := AuditItem{ID: t.ID}
		sb, e := auditFile(root, t.ID+"/state.json", maxConfig)
		var s State
		if e != nil || strictJSON(sb, &s) != nil {
			item.Issues = append(item.Issues, "state_missing_or_invalid")
		} else {
			item.RecordedStatus = s.Status
			if s.Status != "completed" {
				item.Issues = append(item.Issues, "task_not_completed")
			}
			if s.Response != nil && !s.Response.BodyComplete {
				item.Issues = append(item.Issues, "response_not_complete")
			}
			if s.Status == "completed" && s.RawSHA256 == "" {
				item.Issues = append(item.Issues, "raw_response_unverified")
			}
			if s.RawSHA256 != "" {
				body, e := auditFile(root, t.ID+"/response.json", maxResponse)
				if e != nil || digest(body) != s.RawSHA256 {
					item.Issues = append(item.Issues, "raw_response_hash_mismatch")
				}
			}
			if len(s.Artifacts) == 0 {
				item.Issues = append(item.Issues, "no_delivered_artifacts")
			}
			for idx, a := range s.Artifacts {
				af := AuditFile{File: a.File}
				if !strings.HasPrefix(a.File, t.ID+"/") || strings.Count(a.File, "/") != 1 {
					af.Issues = append(af.Issues, "invalid_artifact_path")
				} else {
					data, e := auditFile(root, a.File, maxOutputImage)
					if e != nil {
						af.Issues = append(af.Issues, "artifact_missing_or_unreadable")
					} else {
						af.SHA256 = digest(data)
						if af.SHA256 != a.SHA256 {
							af.Issues = append(af.Issues, "artifact_hash_mismatch")
						}
						im, decoded, e := decodeVerified(data)
						if e != nil {
							af.Issues = append(af.Issues, "artifact_decode_failed")
						} else {
							af.Format, af.Width, af.Height = im.Format, im.Width, im.Height
							if im.Format != a.Format || im.Width != a.Width || im.Height != a.Height || len(data) != a.Bytes {
								af.Issues = append(af.Issues, "recorded_metadata_mismatch")
							}
							if t.Spec.Format != "" && im.Format != t.Spec.Format {
								af.Issues = append(af.Issues, "delivery_format_mismatch")
							}
							if t.Plan.TargetWidth > 0 && (im.Width != t.Plan.TargetWidth || im.Height != t.Plan.TargetHeight) {
								af.Issues = append(af.Issues, "target_dimensions_mismatch")
							}
							if r, _, _ := ratioNum(t.Plan.Ratio); r > 0 && absRatio(im.Width, im.Height, r) > .025 {
								af.Issues = append(af.Issues, "target_ratio_mismatch")
							}
							alpha := transparent(decoded)
							if alpha != a.HasTransparency || (t.Spec.Background == "transparent" && !alpha) || (t.Spec.Background == "opaque" && alpha) {
								af.Issues = append(af.Issues, "transparency_mismatch")
							}
						}
						if prev, ok := seen[af.SHA256]; ok {
							af.DuplicateOf = prev
							item.Warnings = append(item.Warnings, "exact_duplicate_delivery")
						} else {
							seen[af.SHA256] = a.File
						}
					}
				}
				// Independently check the saved native image rather than trusting metadata.
				nativeOK := false
				for _, ext := range []string{"png", "jpg", "webp"} {
					data, e := auditFile(root, fmt.Sprintf("%s/native-%02d.%s", t.ID, idx+1, ext), maxOutputImage)
					if e != nil || a.NativeSHA256 == "" || digest(data) != a.NativeSHA256 {
						continue
					}
					im, e := inspectImage(data)
					if e == nil && im.Width == a.NativeWidth && im.Height == a.NativeHeight && nativeMismatch(t.Spec, t.Plan, im.Width, im.Height) == "" {
						nativeOK = true
					}
					break
				}
				if !nativeOK {
					af.Issues = append(af.Issues, "native_image_missing_or_contract_mismatch")
				}
				if len(af.Issues) > 0 {
					rep.Status = "REVIEW"
				}
				item.Files = append(item.Files, af)
			}
		}
		inputs := append([]string{}, t.Spec.Images...)
		if t.Spec.Mask != "" {
			inputs = append(inputs, t.Spec.Mask)
		}
		for _, p := range inputs {
			b, e := auditFile(root, p, maxInputImage)
			if e != nil || !strings.HasPrefix(p, "inputs/") || strings.Count(p, "/") != 1 || !strings.HasPrefix(filepath.Base(p), digest(b)+".") {
				item.Issues = append(item.Issues, "reference_snapshot_invalid")
				break
			}
		}
		if len(item.Issues) > 0 {
			rep.Status = "REVIEW"
		}
		rep.Tasks = append(rep.Tasks, item)
	}
	return rep, nil
}
