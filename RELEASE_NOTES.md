# lchuang-image-api v3.0.0-rc.3

This is a release candidate. It is not the v3.0.0 stable release, and the remaining release gates are listed in `FINAL_ACCEPTANCE.md`.

## Included

- Standalone Go executors for Windows amd64/arm64 and candidate Linux/macOS amd64 packages, with build inventory and SHA-256 checks.
- Static lossless WebP output and offline preparation without external image tools. Animated WebP and other animated raster formats remain unsupported.
- Hash-bound manual visual reviews, standardized `quality-report.json`, and `needs_review` until a reviewer records a complete passing score.
- Job-level and output-root retention limits that stop new writes without deleting existing history.
- Explicit POSIX rollback, alongside staged Windows installation and rollback.
- Existing response journaling, conservative unknown-result handling, local response recovery, and no automatic paid retries.

## Limits

- ICC and CMYK color conversion is not implemented. Transformations that would lose or reinterpret embedded profiles are rejected; unchanged bytes can be retained.
- A local capability profile does not prove that a gateway supports a model or resolution.
- Human visual review is required for product identity, text, composition, and commercial suitability.
- Historical rc.2 acceptance included one response with unknown billing outcome. No new request should be made to recreate that output without gateway reconciliation and explicit authorization.
- No stable tag is created by this candidate workflow. Native platform, real gateway, billing reconciliation, and maintainer approval remain stable-release gates.
