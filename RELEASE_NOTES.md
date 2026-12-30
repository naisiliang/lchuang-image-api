# lchuang-image-api v3.0.0

The stable-version source promotes the functionally accepted RC.4 implementation. Installation must use the newly built, actually published v3.0.0 archives, not renamed candidate packages.

- GPT Image and Gemini/Nano Banana generation and editing, reference-guided serial batches, exact output pixels and native resolution tracking, static PNG/JPEG/lossless WebP, and hash-bound human review.
- Inherit approved Codex gateway and credentials or configure a separate approved gateway. No credentials or private job evidence shipped.
- Eligible generation failures retry at most twice; success stops immediately; exhausted failures report their actual cause. Never-sent pending tasks inherit recorded retry limits; historical unknown and archived attempts are not automatically replayed.
- Maintainer-reported RC.4 functional acceptance: 12 of 13 logical tasks delivered, 15 POSTs including 2 automatic retries, 11 visual PASS, one preserved historical needs_review, one preserved three-attempt gateway 503 failure. A separately successful replacement closes the Gemini logical three-image series; the original batch was not a single-job 3/3 success. This does not guarantee gateway uptime, upstream exactly-once requests, or perfect visual fidelity.

Supported: Windows x64, Linux amd64, macOS Intel. Windows ARM64 is experimental (cross-build only). Apple Silicon and Linux ARM64 are not certified native targets. Windows executables are not Authenticode signed; macOS packages are not Developer ID signed or notarized. Verify SHA256SUMS, BUILD-INFO and GitHub artifact provenance. Provenance is not a platform code signature.

Animation, full ICC/CMYK conversion and unverified protocols are outside scope. The final release build and its checks must succeed before installation as stable.
