# v3.0.0 final release gate

Status: NOT READY. Do not relabel an rc as stable solely because CI is green.

Required evidence for a final tagged release:
- Complete latest-source Windows, Linux and macOS native checks, exact release archive installation/upgrade and rollback evidence; distinguish cross-builds from native runtime tests.
- Locked dependency verification, govulncheck, archive public-file allowlist, archive SHA-256 and source provenance; identify unsigned platforms explicitly. Authenticode requires a legitimate maintainer signing service/certificate, not a fake signature.
- Batch interruption, recovery without resending, locks, 100 mock requests, technical audit, image limits and format/orientation tests.
- Real candidate gateway evidence for default GPT Image, explicitly selected GPT and Gemini models, reference edits, complete batch, no automatic retry and manual billing reconciliation for any unknown request. Prior rc.1/rc.2 results are historical evidence only. Never use a user's paid gateway without express authorization.
- Real visual review separate from technical QA. Clearly state unsupported WebP encoding, complete ICC transforms, provider-side recovery, unverified protocols, and platform limitations. Preserve native bytes; no claimed native pixels from local upscale.
- Maintainer approves scope and documented residual risks; no open blocker or unsupported feature marketed as tested. Publish exact version tag and matching preverified archives. Keep prior releases immutable.

Current workflow intentionally only publishes RC versions as prereleases. A final release workflow/version change must follow this gate and the maintainer's review of actual evidence.
