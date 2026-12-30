# v3.0.0 Final Release Gate

Status: FUNCTIONAL GO and maintainer-approved for controlled stable publication. Exact stable source CI, tag build, package checks and provenance verification remain required. Publication is not complete merely because this approval is committed.

## Current evidence

- Commit 014a58f8133e013dda1bbd3d89e4ce007f4d1b6d passed [Core CI](https://github.com/naisiliang/lchuang-image-api/actions/runs/52531999906) and [candidate packaging](https://github.com/naisiliang/lchuang-image-api/actions/runs/52532043721). Native Windows x64, Linux amd64 and macOS Intel installation, upgrade and rollback smoke checks passed. The maintainer subsequently reported a successful Windows x64 installed candidate offline acceptance (9 image-processing and 2 recovery tests); that package predates automatic retries.
- Commit 0c57ec01fd0851494b2da5f0f7194cc9d9527719 passed [Core CI attempt 2](https://github.com/naisiliang/lchuang-image-api/actions/runs/52559999371) on Windows, Linux and macOS Intel, including the new retry tests, Linux race/vulnerability checks, 100 serial mock image tasks, native x64 package smoke tests, and Darwin ARM64 cross-build. The first macOS attempt was cancelled before setup owing to hosted-runner availability.
- The release documentation repair after that commit does not modify executor source, dependency versions, install scripts, or workflows. The publishing workflow must still validate and attest the exact new candidate archives. Earlier packages are not evidence that the installed retry-enabled candidate has been live-tested.

## Required stable gates

1. **Source and package integrity:** exact clean source commit; locked module verification and vulnerability scan; approved platform matrix; allowlist/symlink checks; BUILD-INFO.json, archive SHA-256, aggregate SHA256SUMS and verified repository provenance. No credentials, private configuration, images, prompts, job history or response data in public packages.
2. **Install and rollback:** test native Windows x64, Linux amd64 and macOS Intel archives, install/upgrade/rollback, bind, doctor, version and offline capabilities. Compare fixture configuration and authentication hashes; preserve user settings and history. Cross-builds are not native runtime tests.
3. **Image integrity:** static PNG/JPEG/WebP decode and output, animation rejection, actual/native/final dimensions, alpha, EXIF direction, unchanged embedded profile preservation and refusal of unsupported ICC/CMYK conversions. Never pass off local resizing as native generation.
4. **Visual quality:** inspect actual generated pictures for prompt adherence, composition, clarity, editing accuracy and product identity when relevant. Use hash-bound quality-report.json and the documented human-review criteria. Technical audit cannot certify visual quality. If visual inspection is unavailable, retain needs_review.
5. **Task reliability:** test transient failure recovery on attempt 2 or 3, exhaustion after at most three attempts, precise safe error reporting, no retry after success, permanent failure handling, separate attempt records, exact request fingerprint checks, interruption/oversized-response/storage faults, verified recovery, historical unknown non-replay, process locks, storage limits and 100 serial mock requests. Do not add an outer retry loop or silently substitute a model or protocol.
6. **Live gateway acceptance:** use the actual installed retry-enabled candidate and exact approved gateway; complete the generation/edit/reference/three-item batch matrix for GPT Image and Gemini. Use up to ten logical image tasks and thirty actual image POST attempts as defined in REAL_GATEWAY_ACCEPTANCE_PLAN.md. Preserve sanitized evidence and check deliverables, exact requested model, actual dimensions, attempts, final errors, configuration integrity and visual review. The maintainer's direction is to prioritize functional delivery; pricing quotes and historical billing reconciliation are not release prerequisites. A separate authorization for maintainer-operated live acceptance is distinct from ordinary user-requested generation, which runs without price confirmation.
7. **Release and maintenance:** review exact final source, documented support boundaries, unsigned-platform status, all archives/checksums/provenance and actual acceptance evidence. No open blocking defects or unsupported claims. Build and verify the stable-version archives under the final stable tag; do not rename candidate archives as stable.

## Outstanding work and support boundaries

- The rc.3 live matrix delivered 9/10 images (11 POSTs), but failed the existing acceptance rules. rc.4 must pass the focused regressions and fresh live checks. Historical rc.1/rc.2 live passes and offline mock results do not certify it.
- Actual candidate publication/attestation and installed latest-package acceptance must be checked independently.
- Historical rc.2 T08 remains unknown. Preserve the old evidence; never replay it automatically. The maintainer removed its billing status as a functional release gate. New retries may create another upstream image if an earlier transport outcome is unknown; this is not upstream exactly-once execution.
- Windows binaries are not Authenticode signed; macOS packages are not Developer ID signed or notarized. Disclose this and obtain maintainer approval of the release scope. Provenance does not replace platform signatures.
- Windows ARM64 is cross-built, not natively verified. Apple Silicon and Linux ARM64 are not certified native release targets. Only advertise verified platform support.
- Full ICC-to-sRGB/CMYK-to-RGB conversion, animated images, autonomous semantic visual certification, and new unimplemented provider protocols remain outside the supported scope.

See STABLE_READINESS_REPORT.md and TEST_REPORT.md for historical evidence, and REAL_GATEWAY_ACCEPTANCE_PLAN.md for the current live matrix.

## Release decision

Publish rc.4 only through its existing verified prerelease workflow. Create v3.0.0 stable only after the exact release has met the required gates and maintainer approves the supported scope; until then keep candidate status.

## RC.3 live findings and RC.4 corrective scope (2026-12-30)

- Four GPT outputs exceeded the requested tier's planned raster while matching aspect: 1672x941 versus 1536x864; 1254x1254 versus 1024x1024. Tier minimum and exact final/native size are separate contracts. Accept larger same-aspect tier-only results, report the mismatch honestly, keep exact final target checks and strict native mode, and reject lower native pixel floors. Do not claim the gateway honored the exact size parameter.
- A never-sent pending item executed through resume timed out before headers. The RC.3 CLI bypassed bounded retry on resume. Persist the new job's attempt limit and inherit it for never-sent pending tasks. Existing unknown tasks and archived attempts remain non-replayable. Legacy jobs lacking an explicit attempt policy retain single-attempt resume behavior.
- The maintainer-side reinspection of the saved M04 image contradicts the reported bottom crop; the full product base is visible. Correct the review against the actual file, not the contact sheet alone; preserve the prior record. No private image or raw response is included in this repository. Add full-product framing guidance without rewriting old request fingerprints.
- RC.3 release run 52565994583 succeeded including the attestation step. This is workflow evidence, not independent local signature verification. Verify the installed exact archive's provenance with gh attestation verify. Authenticode remains unavailable.
- The historical RC.3 result stays NO-GO; the new candidate has not yet passed its regressions or live acceptance. Focused RC.4 checks must cover GPT tier vs strict native/exact final size, resumed transient failures and exhaustion, and no replay of old unknown/archived tasks. No new price prerequisite.

## RC.4 supplemental acceptance (2026-12-30)

Maintainer-provided reports identify the installed candidate as `c0b2232c9e43ab4dad885ef7219c9ad30ea05e5d`. The two RC.4 live phases delivered 11/12 logical tasks in 14 POSTs; 10 visual PASS, one historical needs_review retained, one undelivered. E03 received three HTTP 503 gateway-unavailable responses, stopped at the retry cap, and was not replayed; E04/E05 completed via resume of unsent tasks. No new executor defect established. GPT E06 passed its visual follow-up. Prior retry mock 11/11, native-runner CI and candidate publication/provenance evidence retained. This does not certify 100% gateway availability.

Subsequent E03-R1 evidence closes the logical series as documented below. Do not replay historical unknown or exhausted jobs. No price gate. Stable publication is tag-only and refuses business-source drift from the verified candidate.

## Final functional closure (2026-12-30)

- Maintainer-provided final acceptance and structured results report functional GO for RC.4 `c0b2232c9e43ab4dad885ef7219c9ad30ea05e5d`. E03-R1 is a separate successful Gemini white-background replacement (HTTP 200, one attempt, 2048x2048 native JPEG to same-size PNG, technical and visual PASS). Original E03 retains three HTTP 503 responses. E04/E05 were resumed pending tasks; the replacement completes the logical series across jobs, not a single-job 3/3 success.
- Combined RC.4 evidence: 13 logical tasks, 12 deliveries, 15 POSTs including two retry POSTs, 11 visual PASS, one historical needs_review, one no-artifact gateway failure, zero unknown. Same-commit candidate installation and provenance reported verified. Earlier failed records remain unchanged. This is not a population success-rate guarantee.
- Release engineering commit `6b9491048f2b7519fc8d62536b4500d00aeb06be` passed [three-platform Core CI](https://github.com/naisiliang/lchuang-image-api/actions/runs/52767708195), including packaging-policy tests. Stable version source preparation changes only allowlisted release metadata/docs relative to that commit. Exact stable-tag packages still require fresh builds and checks.
- Report confirms supported Windows x64, Linux amd64, macOS Intel; experimental Windows ARM64; unsigned Windows/macOS and absent macOS notarization disclosed. The current configured gateway is reported approved and local configuration/authentication remained unchanged during the test phase. A pre-phase configuration hash discrepancy remains unexplained and explicitly awaits maintainer confirmation of the intended current configuration. No approval record is created on this preparation branch until actual approval is provided. Private evidence, keys, configuration, hashes of credentials, local paths and images are excluded from publication.

## Maintainer approval (2026-12-31)

The maintainer explicitly confirmed the intended current Codex configuration and gateway, accepted Windows x64, Linux amd64 and macOS Intel support and unsigned Windows/macOS distribution, recognized final functional acceptance, and authorized v3.0.0 build, verification and GitHub publication. Windows ARM64 remains experimental; no native Apple Silicon or Linux ARM64 certification is claimed. The pre-existing configuration hash discrepancy is retained as unexplained history, not attributed to the executor. The approval is recorded in STABLE_RELEASE_APPROVAL.json. Prior pending approval statements above describe historical stages, not current blockers. Exact stable source CI and tag verification remain mandatory. No new paid image tests are required unless business source changes.
