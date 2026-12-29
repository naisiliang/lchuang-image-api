# v3.0.0 Final Release Gate

Status: NOT READY. Keep `skill/lchuang-image-api/VERSION` at its current release-candidate value. Do not create or move a stable tag because CI is green.

The phase-by-phase work record is `STABLE_READINESS_REPORT.md`. The zero-call live matrix and authorization prerequisites are in `REAL_GATEWAY_ACCEPTANCE_PLAN.md`.

## Current Evidence

Source commit `014a58f8133e013dda1bbd3d89e4ce007f4d1b6d` passed [three-platform Core CI](https://github.com/naisiliang/lchuang-image-api/actions/runs/52531999906) and [candidate package verification](https://github.com/naisiliang/lchuang-image-api/actions/runs/52532043721). Native Windows x64, Linux amd64, and macOS Intel install/upgrade/rollback smoke checks passed. Windows ARM64 and Apple Silicon remain cross-build-only. The candidate workflow's `publish` job was skipped on the review branch.

This evidence covers packaging and offline installation behavior only. It does not close the unresolved historical billing status, establish current GPT/Gemini gateway compatibility, or replace human image review.

## Required Gates

1. **Source and package integrity:** exact clean source commit; locked module verification and vulnerability scan; Windows amd64/arm64, Linux amd64, and macOS amd64 archives; `BUILD-INFO.json`; per-archive SHA-256 and aggregate `SHA256SUMS`; allowlist checks with symlink rejection; no config, auth, tests, reference images, task data, responses, or private files in an archive.
2. **Install and rollback:** run exact candidate archives on native Windows, Linux, and macOS environments. Test install, upgrade, explicit rollback, `bind`, `doctor`, `version`, and offline `capabilities`. Compare config/auth hashes before and after each fixture. Distinguish native runtime results from cross-compilation; Windows ARM64 and Apple Silicon need native tests before claiming those targets.
3. **Image and color integrity:** static PNG/JPEG/WebP decode and output tests, animation rejection, exact/native dimensions, alpha, EXIF orientation, profile-preserving no-op, and refusal of unverified ICC/CMYK transforms. No profile removal may be described as color conversion. Keep local post-processing separate from model-native pixels.
4. **Visual quality:** `quality-report.json` is schema-checked and defaults to `needs_review`. A real human review must view the images and score every applicable criterion. For production product series, each image must meet the documented identity threshold and no severe structural divergence may remain. Technical audit alone cannot pass this gate.
5. **Task reliability:** local mock tests cover 100 serial requests, timeouts and HTTP failures, interrupted/oversized responses, process interruption, storage failure, unknown outcome, verified local recovery, resume without duplicate POST, cross-process/job-root locks, bounded storage, and batch partial failure. Any unknown state must block duplicate submission.
6. **Gateway acceptance:** obtain fresh explicit authorization for exact domain, model IDs, protocols, request count, and numeric spend cap. Complete generation, edit/reference, and three-item batch scenarios for GPT Image and Gemini with saved evidence. Reconcile any unknown billing with the gateway. Historical rc.1/rc.2 evidence is not current rc.3 gateway evidence.
7. **Release and maintenance:** maintainer reviews the exact commit, source diff, documented limits, unsigned-platform status, release assets, checksums, provenance, and residual issues. No open P0/P1, unsupported behavior marketed as verified, or unresolved billing incident. Publish stable only from a reviewed exact commit with immutable matching assets.

## Known Stable Blockers

- Historical rc.2 batch item T08 returned an incomplete response and its billing outcome remains unknown in the prior acceptance record. Do not retry it. Reconcile with the gateway operator before stable approval; current safeguards cannot reconstruct bytes already lost by the old executor.
- The rc.3 final live gateway matrix has not been authorized or run. No current real-gateway pass can be inferred from mock results or older releases.
- No current, reliable gateway price schedule is present. The final plan computes a ceiling only after exact model/route prices are supplied.
- Windows executables and Apple packages are not Authenticode/Developer ID signed. GitHub provenance and checksums do not replace platform code signing.
- ICC-to-sRGB and CMYK-to-RGB conversion are not implemented. Such transformed inputs are rejected; verified external conversion is required.
- Windows ARM64 and Apple Silicon runtime support must be evidenced natively if advertised as production-ready targets.

## Release Decision

Create `v3.0.0` only after every required gate has evidence attached to the exact source commit, every blocker is resolved or explicitly removed from the stable support scope by the maintainer, and no user configuration or task-history data is used as an unapproved fixture. Until then, keep the release-candidate label and prerelease-only workflow behavior.
