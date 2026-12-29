# Stable Readiness Work Record

Status is evaluated against the current isolated source branch. This work sends no live image requests and does not modify the installed Skill or Codex configuration.

| Stage | Status | Evidence | Current limit |
|---|---|---|---|
| 1. Installer security regression | BLOCKED pending exact-commit GitHub platform jobs | `TEST_REPORT.md`; Candidate release workflow run to be attached | This Windows host can run Windows packages; Linux/macOS native install, upgrade, and rollback require native runners. |
| 2. Image formats and color protection | PASS for static WebP and conservative protection behavior | `cmd/lchuang-image/webp_support_test.go`, `cmd/lchuang-image/metadata_test.go` | ICC/CMYK conversion is explicitly not implemented; transformed profile-bearing inputs are refused. |
| 3. Production reliability | PASS for local implementation regressions | `cmd/lchuang-image/quality_test.go`, `cmd/lchuang-image/storage_limits_test.go`, `TEST_REPORT.md` | Historical rc.2 T08 remains unknown until billing reconciliation; native Linux race result is pending. |
| 4. Final live acceptance preparation | BLOCKED for a numeric currency cap | `REAL_GATEWAY_ACCEPTANCE_PLAN.md` | Current exact gateway price schedule is unavailable. No paid requests are authorized or sent here. |
| 5. Stable release readiness | BLOCKED | `FINAL_ACCEPTANCE.md` | Live rc.3 gateway evidence, historical unknown billing reconciliation, native platform evidence, and maintainer approval remain open. |

## BATCH-UNKNOWN-001

Prospective controls are durable pre-request task state, bounded partial-response retention, an explicit `unknown` state, and a guard against resubmitting tasks with response evidence. `recover` only processes complete hash-verified local responses. The old rc.2 T08 response was not retained; no code change can reconstruct it. Reconcile gateway request and billing records, and do not resend. The historical issue remains a stable blocker until closed with evidence.
