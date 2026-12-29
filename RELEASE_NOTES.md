# lchuang-image-api v3.0.0-rc.4

Corrective candidate after real RC.3 gateway acceptance (9 of 10 image tasks delivered, one recovered retry). Not a stable release.

- GPT tier requests accept verified larger native dimensions when both dimensions meet the minimum and aspect matches. Requested native size and actual raster stay visible. Strict native and exact final pixel controls are retained, no fake upscale.
- New jobs record their maximum attempts (three, or one with --no-retry). Never-sent resumed items inherit that policy; historical unknown and archived prior attempts are not automatically replayed. Legacy jobs without policy stay single-attempt.
- Clear transport error codes and independent attempt reporting; full-product prompt framing and hash-bound visual review guidance.
- All RC.3 GPT/Gemini generation/edit, reference batch, static WebP, offline image prep, audit, recover and install protections remain.

Windows x64, Linux x64, macOS Intel are the native test targets; Windows ARM64 cross-build is experimental. Full ICC/CMYK transforms and animated formats are unsupported. Unsigned platform executables and non-notarized macOS archives are disclosed. Use archive SHA-256 and independently verify GitHub provenance. Final live acceptance and exact package validation are required before stable.

See FINAL_ACCEPTANCE.md for gates, and the current CI/release workflow for actual results.
