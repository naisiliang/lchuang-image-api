# v3.0.0 — stable release preparation

- Promote the functionally accepted RC.4 generation, editing, batch, image integrity and bounded retry implementation without business-code changes.
- Document the final logical Gemini series closure while retaining historical gateway and visual-review failures.
- Add explicitly approved tag-only stable publication, native package checks and artifact provenance verification. No new provider protocol or platform signing is claimed.
- Final stable archives must be built under the approved tag; candidate archives are not stable archives.

# v3.0.0-rc.4 corrective candidate (2026-12-30)

- Distinguish GPT tier minimum/aspect from strict native exact pixels and final exact output; preserve larger valid images with actual pixel metadata and explicit size warning.
- Persist max_attempts and honor it for never-sent resumed tasks; preserve --no-retry and legacy conservative resume; fail closed if prior attempt archive exists.
- Report transport error code in exhausted generation failures; avoid counting a synthesized pending review state as an actual attempt.
- Require full-file visual review, add whole-product framing guidance and preserve review corrections. Add targeted tests for observed size pairs and resume before-header timeout.
- Candidate only; test results pending. Previous rc.3 live evidence is retained.

# Changelog

### Candidate retry policy update

- New `run` and `batch` automatically retry eligible generation failures up to twice, preserving separate attempt evidence, same approved request and final cause. Add `--no-retry`, offline maximum attempt counts and structured attempt reports. Historical resume/recover remain non-replaying. Remove price quotation as a functional acceptance prerequisite.

## 3.0.0-rc.3 — response reliability candidate

- Decode static WebP input and original responses and encode static lossless WebP output using pinned pure-Go modules. Animation remains rejected; no terminal image environment is required.
- Preserve unchanged source bytes with ICC, sRGB, non-sRGB PNG metadata, or CMYK. Reject transformations that would reinterpret or drop those profiles; full ICC/CMYK conversion is not implemented.
- Add hash-bound human visual reviews and standardized quality reports. New output stays `needs_review` until an actual reviewer scores all nine criteria; technical integrity is separate from visual suitability.
- Bound storage to 100 jobs per output root and 2 GiB per job, with explicit stale root lock handling and no automatic history deletion. Add an explicit POSIX rollback command.
- Allowlist public release files, reject package symlinks, record build inventory, verify module checksums and run vulnerability scanning; prepare verified native x64 POSIX archives and GitHub provenance for candidate releases. Final stable promotion remains manual after acceptance.

- Add offline batch-plan, local model capabilities and independent job audit; detect technical delivery faults and exact duplicates without claiming semantic visual verification or resending requests.
- Add opt-in macro product, editorial layout and architecture prompt guidance; preserve existing prompt templates and literal-prompt behavior.
- Add POSIX native archive packaging and staged offline installer; preserve existing binding/local config/user registry on upgrade, back up prior installation, and test native Linux/macOS installation in CI. Public POSIX release assets remain pending.
- Add 100 serial local mock POST stress regression, technical audit and resume check; do not allow pending tasks with prior response evidence to proceed to request submission.

- Journal response headers and phase timings before consuming the response body. Keep bounded private partial response files, distinguish read, cap and storage errors, record observed bytes and SHA-256, and never treat incomplete transport as a delivered image.
- Verify complete response markers and hashes before local promotion/recovery; no automatic paid resend. Explicit unknown count, reconciliation guidance and stronger pending-state guards. Keep rc.2/legacy job recovery; no model routing or request fingerprint change.
- Exercise truncated HTTP 200, timeout, declared/body caps, simulated write failure, abrupt process kill, cross-process locking, verified recovery and legacy jobs using local fixtures only.
- Avoid redundant full image decoding in unchanged delivery and contact sheets; synthetic 4K/8K unchanged image checks. Keep PNG/JPEG/static WebP pixel checks and documented format limits.
- Add on-demand commercial product series and safe recovery guides. Production quality, live rc.3 gateway and platform checks remain separate release gates.

## 3.0.0-rc.2 — stability release candidate

- Fix Windows PowerShell 5.1 upgrades of non-ASCII Codex paths: read Go-generated UTF-8 binding JSON explicitly as UTF-8. Verified original and process-isolated full archive installation sequences on PowerShell 5.1 and 7 (diagnostic run 52246166933). Keep Unicode path and independent gateway regressions in the release gate.

- Harden independent Windows installation: the core validates and imports an explicitly selected JSON file after approval; missing or invalid input fails without falling back. Verify exact imported bytes before replacement and after installation. Preserve the existing config on upgrades. Windows CI tests the checksummed extracted release archive in both PowerShell 5.1 and 7; publish remains gated on all checks.

- Earlier Windows release repair: explicitly select the staged/installed skill directory for bind/doctor, verify imported bytes, and assert both gateways use the independent configuration in installer CI.

- Validate native resolution/ratio separately from final local delivery; reject false completion when native tier is too small; explicit tier no longer overwritten by exact target size.
- Independent job schema, rc.1 local response recovery, explicit no-network migration of legacy unsent tasks; deterministic full request fingerprints including multipart content and reference hashes, excluding credentials.
- Preserve explicit false/empty batch overrides; reject null, duplicate and unknown fields.
- Status rechecks artifacts and reports recoverable/integrity_failed; hash saved raw responses and native images; do not trust modified cached originals.
- Preserve Retry-After safely; read-only Gemini discovery uses configured API version and bounded pagination. Unknown native tiers require verified registry capability for both model families.
- Extend scoped Codex TOML reader to provider/profile inline tables; retain installed binding on upgrade; support independent config import. Full TOML grammar and session overrides remain out of scope.
- Embed the single VERSION source into Go; Windows installer checks version agreement. Expand CLI, race, integrity and legacy regression tests.
- No changes to default GPT model, optional independent gateway, approval checks or no-auto-resend policy. Still a prerelease: live GPT/Gemini and real Codex workflows require acceptance testing.

## 3.0.0-rc.1 — release candidate

Replaces the duplicated v2.5 PowerShell/Python API code with a single standalone Go client. Adds inherited/optional per-family configuration, explicit full gateway approval, model registry plus dynamic GPT Image and Gemini names, serial journaled jobs, hashed reference snapshots, bounded streamed response storage, deterministic PNG/JPEG integrity and pixel processing, raw recovery, 12 prompt workflows, quality reports/contact sheets, transactional staged install and backup, and source release/CI workflows.

Important limits: not yet real-gateway or Windows machine certified; PNG/JPEG only; scoped Codex TOML parser; advanced Gemini Interactions and OpenAI Responses adapters are explicit/experimental. Model names do not certify upstream availability. No automatic paid retries or provider fallbacks. The default remains `gpt-image-2`; the user may change it via local configuration if the gateway retires that model.

## GitHub distribution

Repository initial publication adds a checked, version-pinned Windows installer downloader and a main-branch prerelease workflow. Core behavior is unchanged.
