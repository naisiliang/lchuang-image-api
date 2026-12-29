# CLI quick reference
Run from any working directory, using the actual executable in the installed skill. `doctor` is offline; `models --family openai|gemini` optionally makes a read-only authenticated request to the approved gateway. Listing does not prove image capability. `plan` is offline and shows a sanitized request plan (no prompt, keys or Base64). `run` sends one request per task; `--n` 1..100 repeats a prompt serially. `batch --plan FILE` accepts a JSON document with optional `defaults` (same fields as a task), `shared_images`, and `tasks`. Paths in batch files are relative to that file, or absolute. Explicit task fields override batch defaults, including false and empty arrays/strings; omit to inherit. Shared reference images always remain included. Null/duplicate fields are rejected. Each task needs a prompt after inheritance; `name` is an ASCII filename slug. Shared references are included in every task; inputs are copied and SHA-256 checked.

Task fields: `model`, `family`, `protocol`, `prompt`, `images`, `mask`, `ratio`, `resolution`, `size`, `quality`, `background`, `format` (png/jpeg/static lossless webp), `resize` (pad/crop/stretch/native), `allow_upscale`, `workflow`, `no_optimize`, `preserve`, `negative`, `name`.

`--resolution 1K/2K/4K/8K` means native tier request, independent of exact local delivery size. Explicit GPT tier checks requested native pixels; Gemini checks a conservative long-edge floor and native ratio. Native mismatch remains needs_review even after local upscale; these are technical checks, not optical resolution certification. `--size WIDTHxHEIGHT` means exact delivered size if possible with verified processing. `--resize pad` is the default, no crop, no upscaling unless explicitly authorized. A raw image requiring upscale is retained and marked needs_review; no new paid request is required. Native images and final images are separate. Exact pixel bounds: 64..8192 per axis, <=64 Mi pixels, ratio 1:8..8:1. Gateway and model capabilities can be narrower.

`--out-dir DIR` sets a parent; results are isolated in a unique job folder. The report lists task IDs, paths and native/final sizes; `contact-sheet.jpg` previews up to 36 tasks. `quality-report.json` starts at `needs_review`; a technical PASS does not mean visual PASS. A report's relative `file` paths are relative to `job`. Output files are never reused across jobs. The output root allows at most 100 stored jobs and each job directory is bounded to 2 GiB; a limit stops writes and preserves history. Results may contain more images than expected if gateway returned multiple; no further requests are made for these.

`status --job DIR` checks current artifact hashes and builds report; missing files with preserved raw response are recoverable, damaged files without a usable response are integrity_failed. Move conflicting files aside before local recovery. `recover --job DIR` reads complete stored responses; `recover --job DIR --allow-upscale` explicitly authorizes local upscaling of a retained original without a new paid POST; if explicit URL downloads are enabled it may fetch an image without sending an API key. `resume --job DIR` processes stored results and only submits pending tasks. A prior uncertain or failed task blocks later unsent tasks unless human explicitly requests `--continue-pending`; it never retries the failed task. Pending rc.1 tasks must first be reviewed and explicitly adopted via `migrate --job DIR` (type MIGRATE, no paid request); completed tasks and stored responses are recoverable without migration. New plans have a schema version independent of app version and a deterministic request fingerprint; edits to prompts/parameters/references block pending sends. `retry --job DIR --task ID` requires human confirmation and makes a new job. `unlock --job DIR` requires confirmation and is only for stale locks after the previous process is definitely stopped. Do not delete a raw response or manifest to force regeneration.

Protocol auto selection uses model family (GPT Image / Gemini image-like names) or registry. Unknown aliases need `--family` or explicit protocol. `openai` (Images) and `gemini` (`generateContent` v1beta) are defaults; `gemini-v1` is explicit. `openai-responses` requires configured `responses_model`; `gemini-interactions` requires configured `api_revision`. These two explicit adapters are experimental until verified against your gateway. A request error never changes the model, parameters, protocol or gateway automatically.

For rc.3 receive diagnostics, bounded partial files, verified local promotion, phase timings and unknown-outcome reconciliation, see [reliability.md](reliability.md). Never disclose or auto-delete private raw/partial responses. A complete HTTP body still requires image decode and delivery validation.

## Offline professional commands (rc.3 development)

Use the installed native executable. PowerShell examples use `& $exe`; on POSIX use `"$exe"` instead.

- `batch-plan --plan FILE`: validates every batch item against the current local registry, approved endpoint and reference files; outputs the initial planned POST count and maximum with retries, per-item model, protocol, reference count, optimization/upscale flags and sanitized plan. No job or image is generated, and no request is sent. Changes to files or configuration after preview require another preview; batch itself revalidates and snapshots inputs.
- `capabilities --model ID [--family openai|gemini] [--protocol ID]`: reports the local model capability profile, including conservative inferred profiles for new names. `gateway_availability=not_verified` is intentional. Does not query a model list or certify supported native resolutions.
- `audit --job DIR`: uses the job lock; independently checks recorded state, response SHA-256 (when recorded), input snapshot SHA-256, final image decoding, dimensions, format, alpha, native image hashes and recorded native contract. Exact duplicate hashes are flagged as warnings. The report is printed as JSON; it does not alter task records or recover/re-send images. `REVIEW` returns a nonzero exit code and requires inspection. `visual_review=not_performed` always; use actual image viewing for identity, text, composition, and commercial quality. Audit assumes a trusted, locally stored job and does not follow paths outside it.

New workflow IDs: `product-macro`, `editorial-layout`, `architecture`. Existing built-in prompt guidance is unchanged. If an older pending task used one of these names as an unknown custom workflow, its newly built request fingerprint can differ; it will be blocked rather than silently sent with changed wording.

### Human visual review

After actually viewing every delivered image, create a UTF-8 review file. `status` must be `pass` or `needs_review`; a pass requires integer scores from 8 through 10 for all nine criteria: `composition`, `subject_clarity`, `lighting`, `material_realism`, `color_harmony`, `commercial_quality`, `prompt_adherence`, `identity_consistency`, and `ecommerce_use`.

```json
{
  "reviewer": "reviewer name",
  "status": "pass",
  "criteria": {
    "composition": 8,
    "subject_clarity": 8,
    "lighting": 8,
    "material_realism": 8,
    "color_harmony": 8,
    "commercial_quality": 8,
    "prompt_adherence": 8,
    "identity_consistency": 8,
    "ecommerce_use": 8
  }
}
```

Run `review --job DIR --task TASK-ID --review-file FILE`. The saved review includes the verified artifact hashes. If an image changes later, the review becomes stale and `needs_review` returns. A score is a recorded human judgement, not an automated quality certification.

### Offline raster preparation

`prepare-image --input FILE --output NEW.png` (or `.jpg`, `.webp`) checks PNG/JPEG/static WebP and normalizes EXIF orientation. It refuses existing destination files and preserves source bytes. No API request. Static WebP encode is lossless; animated WebP/APNG/GIF is rejected. ICC, explicit sRGB, non-sRGB PNG metadata, and CMYK are not silently converted: unchanged delivery preserves original bytes, while transformations that would lose/reinterpret metadata are refused. There is no bundled ICC-to-sRGB or CMYK-to-RGB conversion. A rotated result's native width/height refer to the encoded source, not the local orientation-adjusted raster. References with non-normal EXIF orientation require a prepared copy and a correspondingly aligned mask; existing pending tasks are not silently modified.

### Automatic generation retry

New `run` / `batch` automatically make at most three attempts per image (two retries), stopping on a verified successful image. Use `--no-retry` on run/batch and their offline plan commands to use one attempt. The executor handles retries; do not implement a second retry loop in Codex. Read `report.json` task `attempts` for safe error diagnostics. Historical jobs are not automatically retried by `resume`/`recover`. See reliability.md for eligible failures and stop conditions.

### rc.4 resolution and resume contract

A GPT resolution tier requests a minimum native raster and matching aspect, not exact equality to the gateway size parameter. Larger valid same-aspect originals satisfy the tier; the actual dimensions and any local transformations are reported. Use --size for exact final pixels, --resize native for strict GPT native matching. Never pass an undersized or wrong-aspect native raster as meeting the tier. New manifests store max_attempts (1 or 3); resume inherits it for never-sent tasks without response/attempt evidence. Legacy manifests remain single-attempt. Recover remains local.
