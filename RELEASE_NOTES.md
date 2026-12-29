# lchuang-image-api v3.0.0-rc.3

Release candidate for Codex image generation and editing. This is **not** v3.0.0 stable.

## What's included

- Install-and-use standalone Go executors; inherit Codex gateway and API-key settings by default, with optional independent gateway configuration. Default model: gpt-image-2. Explicit compatible GPT Image and Gemini model IDs are preserved.
- Professional prompt workflows, reference-image editing, serial product-series generation, batch preflight and technical audit.
- New run/batch tasks automatically retry recoverable generation errors up to twice (three attempts total per image). Stop on success; report final cause and attempt history if unsuccessful. No automatic model/protocol fallback. Permanent errors stop early. No price quotation or separate retry prompt for ordinary image generation. Use --no-retry for one attempt.
- Each attempt retains separate response evidence; recover verified complete responses locally. Historical unknown jobs are not automatically replayed. An interrupted request may already have created an upstream image.
- Static PNG/JPEG/lossless WebP output, EXIF orientation preparation, original-byte preservation, and fail-closed color-profile handling.
- Hash-bound visual-review reports and bounded job retention. Human inspection is required for commercial visual approval; technical audit alone cannot certify it.
- Staged installation, upgrade and rollback. Public-file allowlist, locked dependencies, SHA-256 sidecars, BUILD-INFO.json, aggregate SHA256SUMS and GitHub build provenance.

## Packages and scope

Windows amd64, Windows arm64 (cross-built, experimental), Linux amd64, macOS Intel amd64. Verify actual published assets and checksums; see INSTALL.md. Binaries are unsigned and macOS packages are not notarized. GitHub provenance does not replace platform code signing. Native ARM runtime support is not certified.

Static raster formats only; animated WebP/APNG/GIF and complete ICC/CMYK color conversion are unsupported. A capability profile is not proof of gateway model/resolution availability.

The retry-enabled executor passed three-platform mock/installation CI on commit 0c57ec0 (run 52559999371, attempt 2). Real gateway acceptance of the latest candidate remains pending. No stable tag is authorized by this release. See FINAL_ACCEPTANCE.md for the full gate.
