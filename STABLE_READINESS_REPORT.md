# Current stable readiness (after retry-policy update)

The retry-enabled candidate commit 0c57ec01fd0851494b2da5f0f7194cc9d9527719 passed three-platform Core CI, run 52559999371 attempt 2. The previous macOS attempt was cancelled before tests. The full candidate publishing workflow and exact installed candidate live acceptance are still separate checks. No real image request was sent for this review.

Current functional requirements: automatic retries on recoverable new run/batch failures (two retries at most), stop on success, explicit final cause, preserve attempt evidence, no model/protocol substitution, no automatic replay of historical unknown tasks. Prices and historical billing reconciliation are no longer release gates. Stable remains blocked by latest real gateway acceptance, visual review, verified final archives/provenance and approval of unsigned/platform support boundaries.

The following earlier work record is historical; its price/billing gate language is superseded by this policy and FINAL_ACCEPTANCE.md.

---

# Stable Readiness Work Record

Status is evaluated against the current isolated source branch. This work sends no live image requests and does not modify the installed Skill or Codex configuration. The final cross-platform CI and candidate package verification ran on `014a58f8133e013dda1bbd3d89e4ce007f4d1b6d`.

The POSIX smoke initially failed on JSON spacing and then on a mismatched rollback fixture expectation. Both test defects were corrected; the failures remain visible in runs 52529326940, 52529434568, 52531181538, and 52531229239. The final Core CI and candidate release verification passed on the same source commit. No stable tag or Release was created.

| Stage | Status | Evidence | Current limit |
|---|---|---|---|
| 1. Installer security regression | PASS on Windows x64, Linux amd64, and macOS Intel for source commit `014a58f` | `TEST_REPORT.md`; [Core CI run 52531999906](https://github.com/naisiliang/lchuang-image-api/actions/runs/52531999906); [Candidate release run 52532043721](https://github.com/naisiliang/lchuang-image-api/actions/runs/52532043721) | Windows ARM64 and Apple Silicon were cross-built, not run natively. Candidate `publish` was skipped on this review branch. |
| 2. Image formats and color protection | PASS for static WebP and conservative protection behavior | `cmd/lchuang-image/webp_support_test.go`, `cmd/lchuang-image/metadata_test.go` | ICC/CMYK conversion is explicitly not implemented; transformed profile-bearing inputs are refused. |
| 3. Production reliability | PASS for local implementation regressions and current Linux CI race/mock checks | `cmd/lchuang-image/quality_test.go`, `cmd/lchuang-image/storage_limits_test.go`, `TEST_REPORT.md`; Core CI run 52531999906 | Historical rc.2 T08 remains unknown until billing reconciliation; human visual approval is still required for each production output. |
| 4. Final live acceptance preparation | BLOCKED for a numeric currency cap | `REAL_GATEWAY_ACCEPTANCE_PLAN.md` | Current exact gateway price schedule is unavailable. No paid requests are authorized or sent here. |
| 5. Stable release readiness | BLOCKED | `FINAL_ACCEPTANCE.md` | Live rc.3 gateway evidence, historical unknown billing reconciliation, a numeric price ceiling, Windows ARM64/Apple Silicon native evidence if advertised, signing policy, and maintainer approval remain open. |

## BATCH-UNKNOWN-001

Prospective controls are durable pre-request task state, bounded partial-response retention, an explicit `unknown` state, and a guard against resubmitting tasks with response evidence. `recover` only processes complete hash-verified local responses. The old rc.2 T08 response was not retained; no code change can reconstruct it. Reconcile gateway request and billing records, and do not resend. The historical issue remains a stable blocker until closed with evidence.

## Subsequent maintainer policy change

The above table describes the historical pre-retry validation. The maintainer now prioritizes image delivery, permits two bounded fresh-generation retries, and removes price quotations and historical billing reconciliation as functional release gates. The updated executor and retry regression suite require fresh CI and candidate installation/live acceptance; the earlier pass does not certify this change. T08 remains historical unknown and is not replayed.
