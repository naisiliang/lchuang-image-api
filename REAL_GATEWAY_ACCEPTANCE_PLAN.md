# Final Real-Gateway Acceptance Plan

Status: PREPARED, NOT AUTHORIZED, NOT EXECUTED. No image request or model-list request is sent by this plan.

## Entry conditions

- Confirm the exact target endpoint immediately before execution. The previously authorized expected endpoint is `https://new.lchuangcn.com/v1`; stop if the actual approved endpoint differs.
- Verify the candidate commit, installed Skill version, executor version, and package checksums. Use an isolated output root and preserve all existing jobs.
- Do not read, print, copy, or place API keys in a report. Compare config/auth hashes before and after without exposing file contents.
- Obtain a current written gateway price schedule for each model, protocol, output size, and edit/batch request. No trustworthy prices are available in this workspace, so a numeric currency ceiling cannot be stated yet.
- Before any paid POST, obtain one explicit authorization that names the endpoint, exact models, maximum POST count, and a currency ceiling calculated from the current price schedule. Never retry or fall back automatically.

## Minimum matrix

Every batch item counts as one paid image POST. All tasks request exactly one image; use saved references from already completed acceptance tests and verify their SHA-256 before submission.

| ID | Family and route | Scenario | Requests | Reference inputs | Evidence |
|---|---|---|---:|---:|---|
| GPT-GEN | GPT Image, default `gpt-image-2` | Single image generation at the documented native tier | 1 | 0 | Request plan, route, HTTP, native/final pixels, timing, decode, visual review |
| GPT-EDIT | GPT Image `gpt-image-2` | Edit with a single existing reference | 1 | 1 | Edit endpoint, uploaded reference hash, output integrity and visual change/identity review |
| GPT-BATCH | GPT Image `gpt-image-2` | One three-item serial product batch | 3 | 1 shared | Batch manifest/state/report, three independent outputs, no duplicate POST, visual consistency |
| GEMINI-GEN | Gemini `gemini-nano-banana-3` | Single image generation using the configured native route | 1 | 0 | Exact model ID, protocol, native/final pixels, timing, decode, visual review |
| GEMINI-EDIT | Gemini `gemini-nano-banana-3` | One edit using two references | 1 | 2 | Reference order/hashes, route, output integrity and identity/style separation review |
| GEMINI-BATCH | Gemini `gemini-nano-banana-3` | One three-item serial product batch | 3 | 1 shared | Batch artifacts, request count, independent outputs and consistency review |

Maximum: 10 paid image POSTs (5 GPT, 5 Gemini), zero automatic retries, zero model/interface fallback. A failed, timed-out, incomplete, or billing-unknown POST is retained as unknown and stops that scenario; no replacement request is sent.

## Cost ceiling

Let `Gg`, `Ge`, and `Gb` be the quoted per-image prices for GPT generation, edit, and batch outputs. Let `Mg`, `Me`, and `Mb` be the equivalent Gemini prices. The maximum quoted amount is:

```text
Cmax = Gg + Ge + 3*Gb + Mg + Me + 3*Mb
```

No dollar estimate is asserted until the gateway supplies current prices for the exact routes and output sizes. Before execution, record the quote, currency, quote timestamp, gateway domain, and an explicit numeric spend limit no lower than the calculated cap. If the gateway cannot guarantee or expose this limit, the paid matrix remains blocked.

## Execution and recovery controls

1. Record pre-run config/auth SHA-256 values, installed version, executor hash, endpoint domain, test plan hash, reference hashes, and an empty isolated job root.
2. Run each single-item plan offline; run each batch-plan offline and verify the exact POST total before the corresponding batch command.
3. Save sanitized request metadata and original responses in the isolated test directory. Never publish response bodies, credentials, authentication headers, or sensitive reference material.
4. After each POST, verify state, response evidence, native bytes, final bytes, image decode, actual dimensions, and timing. Inspect the actual image and record a hash-bound human visual review separately from technical checks.
5. Stop on endpoint mismatch, unknown billing, incomplete transport, lost task state, duplicate request evidence, key exposure, or config hash change. Preserve evidence; do not resume a previously submitted unknown task.
6. Recheck config/auth SHA-256 after the matrix. If package rollback is required, use the recorded previous package and keep all job data untouched.

This plan does not authorize execution and does not certify live gateway compatibility.
