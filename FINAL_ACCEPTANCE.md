# v3.0.0 Final Release Gate

Status: NOT READY for stable. The current candidate is v3.0.0-rc.3. A prerelease may be published by the existing verification workflow, but a stable release must not be created merely because CI is green.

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
7. **Release and maintenance:** review exact final source, documented support boundaries, unsigned-platform status, all archives/checksums/provenance and actual acceptance evidence. No open blocking defects or unsupported claims. Build and verify the stable-version archives under the final stable tag; do not rename rc.3 archives as stable.

## Outstanding work and support boundaries

- The new retry-enabled candidate has not yet been accepted against a real GPT/Gemini gateway. Historical rc.1/rc.2 live passes and offline mock results do not certify it.
- Actual candidate publication/attestation and installed latest-package acceptance must be checked independently.
- Historical rc.2 T08 remains unknown. Preserve the old evidence; never replay it automatically. The maintainer removed its billing status as a functional release gate. New retries may create another upstream image if an earlier transport outcome is unknown; this is not upstream exactly-once execution.
- Windows binaries are not Authenticode signed; macOS packages are not Developer ID signed or notarized. Disclose this and obtain maintainer approval of the release scope. Provenance does not replace platform signatures.
- Windows ARM64 is cross-built, not natively verified. Apple Silicon and Linux ARM64 are not certified native release targets. Only advertise verified platform support.
- Full ICC-to-sRGB/CMYK-to-RGB conversion, animated images, autonomous semantic visual certification, and new unimplemented provider protocols remain outside the supported scope.

See STABLE_READINESS_REPORT.md and TEST_REPORT.md for historical evidence, and REAL_GATEWAY_ACCEPTANCE_PLAN.md for the current live matrix.

## Release decision

Publish rc.3 only through its existing verified prerelease workflow. Create v3.0.0 stable only after the exact release has met the required gates and maintainer approves the supported scope; until then keep candidate status.
