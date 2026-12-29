# Final Real-Gateway Acceptance Plan

Status: PREPARED, NOT AUTHORIZED, NOT EXECUTED. No image request or model-list request is sent by this plan.

## Entry conditions

- Confirm the exact target endpoint immediately before execution. The previously authorized expected endpoint is `https://new.lchuangcn.com/v1`; stop if the actual approved endpoint differs.
- Verify the candidate commit, installed Skill version, executor version, and package checksums. Use an isolated output root and preserve all existing jobs.
- Do not read, print, copy, or place API keys in a report. Compare config/auth hashes before and after without exposing file contents.
- Focus on image delivery rather than price estimates. Before maintainer-operated live acceptance, authorize the exact endpoint, models and maximum POST count including bounded retries. Normal user-requested generation uses the default retry policy without a price quotation step. No automatic model/interface fallback.

## Minimum matrix

Every batch item is one logical image task, with one initial POST and up to two retries on eligible failures. All tasks request exactly one image; use saved references from already completed acceptance tests and verify their SHA-256 before submission.

| ID | Family and route | Scenario | Requests | Reference inputs | Evidence |
|---|---|---|---:|---:|---|
| GPT-GEN | GPT Image, default `gpt-image-2` | Single image generation at the documented native tier | 1 | 0 | Request plan, route, HTTP, native/final pixels, timing, decode, visual review |
| GPT-EDIT | GPT Image `gpt-image-2` | Edit with a single existing reference | 1 | 1 | Edit endpoint, uploaded reference hash, output integrity and visual change/identity review |
| GPT-BATCH | GPT Image `gpt-image-2` | One three-item serial product batch | 3 | 1 shared | Batch manifest/state/report, three independent outputs, no duplicate POST, visual consistency |
| GEMINI-GEN | Gemini `gemini-nano-banana-3` | Single image generation using the configured native route | 1 | 0 | Exact model ID, protocol, native/final pixels, timing, decode, visual review |
| GEMINI-EDIT | Gemini `gemini-nano-banana-3` | One edit using two references | 1 | 2 | Reference order/hashes, route, output integrity and identity/style separation review |
| GEMINI-BATCH | Gemini `gemini-nano-banana-3` | One three-item serial product batch | 3 | 1 shared | Batch artifacts, request count, independent outputs and consistency review |

Maximum: 10 logical image tasks; at most 30 image POST attempts (including two retries per task). Stop each task on success, a non-retryable error or exhaustion. No model/interface fallback. Preserve each failed attempt separately; no replay of historical unknown tasks.

## Execution and recovery controls

1. Record pre-run config/auth SHA-256 values, installed version, executor hash, endpoint domain, test plan hash, reference hashes, and an empty isolated job root.
2. Run each single-item plan offline; run each batch-plan offline and verify the initial and maximum POST totals before the corresponding batch command.
3. Save sanitized request metadata and original responses in the isolated test directory. Never publish response bodies, credentials, authentication headers, or sensitive reference material.
4. After each POST, verify state, response evidence, native bytes, final bytes, image decode, actual dimensions, and timing. Inspect the actual image and record a hash-bound human visual review separately from technical checks.
5. Stop on endpoint mismatch, lost task state, unplanned duplicate request evidence, key exposure, or config hash change. For eligible fresh failures let the bounded executor policy complete; report exhausted failures and stop the scenario. Preserve evidence; do not resume a previously submitted unknown task.
6. Recheck config/auth SHA-256 after the matrix. If package rollback is required, use the recorded previous package and keep all job data untouched.

This plan does not authorize execution and does not certify live gateway compatibility.
