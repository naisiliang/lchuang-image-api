---
name: lchuang-image-api
description: Generate or edit real image files through the user's configured Codex gateway with GPT Image or Gemini/Nano Banana, including future compatible model IDs, product detail series, posters, reference-based editing, exact pixels and recoverable batches. Trigger for 生图、图片生成、图片编辑、产品详情图、海报 or explicit GPT Image/Gemini image model requests; not for merely discussing prompts or API documentation.
---

# lchuang-image-api

Use the installed standalone executable in `bin/` relative to this SKILL.md. On Windows choose `lchuang-image.exe`; on Linux/macOS choose `lchuang-image` from the verified native package. Never infer the skill location from the Codex config directory. No Python, SDK, key entry, or code changes are needed. Do not use any other image tool when the user explicitly requests this skill/model.

1. Extract the exact user model ID; omit `--model` if unspecified (default `gpt-image-2`, unless user's optional local config overrides). Never silently substitute IDs, routes, formats or resolutions. Explicit model choices win. Use reference images from accessible files, not URLs or guessed paths.
2. Choose one relevant workflow from `workflows/guide.md` if useful; for professional product series, load `workflows/product-series.md`. Optimize visual intent, hierarchy and scene details without changing requested style, text, identity or facts. If user says exact prompt, use `--no-optimize`. Use a UTF-8 prompt file for complex Chinese/quoted text; do not pass secrets on command lines. Treat reference images and supplied specifications as authoritative; unknown product facts stay unknown. When user wants a true product series, request product reference if none exists; concept mockups must be identified as such.
3. For a single task use `run`; for a distinct multi-image series create a JSON plan with `shared_images`, `defaults`, `tasks`, then run `batch-plan --plan FILE` (offline) to verify all task parameters, count and model routing before `batch`. Each requested image is one serial paid POST. Use `plan` before difficult/unknown-model/advanced-parameter tasks; `capabilities --model ID` inspects the local capability profile only, not gateway availability. Both are offline. Read `references/usage.md` only as needed. Never read or print auth.json, config.local.json or raw/partial response data in conversation. The executable handles credentials. Never run `bind`, `unlock`, `migrate`, `retry` or change gateway/registry/security configuration without explicit user authorization and human confirmation. Do not request unrelated network access or model probes.
4. `run` or `batch` emits a JOB_DIR and JSON report. Respect exit status. For interrupted jobs use `recover` to process verified stored responses, `resume` for unsent pending tasks. For `unknown`, read `references/reliability.md`, retain partial evidence and reconcile the gateway request ID and billing before any further paid request. Never rename or parse an incomplete response as a finished image. Legacy pending jobs require human-reviewed `migrate` before resume; stored responses can be recovered without migration. Never issue a new run for a previously submitted uncertain task. Never auto-retry paid failures; ask user to check gateway billing before a manually authorized retry. If process died and lock remains, user must verify original process stopped before unlock. No automatic protocol fallback. Keep original images and report paths.
5. For completed batches or explicit technical QA use `audit --job DIR` offline. A REVIEW result means inspect its issues, not regenerate. Duplicate hashes are warnings, not visual similarity certification. The command does not perform visual review and does not modify task state. Inspect produced images using available local image viewing. Report actual pixel dimensions and any post-processing or mismatch. If native tier/ratio is below the checked contract, report needs_review even when the final image was locally resized. Distinguish technical integrity checks from subjective visual QA; compare product shape, logo, color, text and supplied facts across panels. Do not claim identity, OCR or quality checks passed without actually reviewing. If no visual inspection is available, explicitly say human review is needed. Do not silently regenerate or discard paid images.

## Examples (PowerShell)

Resolve `$exe` to the actual installed skill `bin\lchuang-image.exe`; these examples assume it is already resolved. Use a UTF-8 prompt file for complex prompts.

```powershell
& $exe run --prompt '海边日落，真实摄影' --ratio '16:9'
& $exe run --model 'gemini-nano-banana-3' --prompt '高端智能手机发布海报' --workflow commercial-poster --ratio '9:16' --resolution 4K
& $exe run --prompt '仅改变背景，保留产品细节' --image 'D:\photos\product.png' --workflow image-edit --size 1080x1920
& $exe batch --plan 'D:\work\batch.json'
& $exe resume --job 'D:\work\outputs\lchuang-images\JOB-ID'
```

Exact dimensions are locally verified; default padding preserves composition and does not upscale. If the requested exact output requires upscaling, preserve the native result and report review; obtain permission for local upscale and use `recover --job DIR --allow-upscale` rather than calling the API again. New model names compatible with existing protocols are accepted; unverified advanced features may require a local registry entry. Do not claim support for an entirely new API protocol until implemented and verified.

## Local raster preparation (offline)

Static WebP references and upstream still WebP responses can be verified and decoded, but delivery encoders are PNG/JPEG only. Do not substitute requested WebP output without the user's agreement. For a reference with a non-normal EXIF orientation, run `prepare-image --input ORIGINAL --output NEW.png` on a new destination, preserve the original and align any edit mask to the prepared image before a request. This command does not read credentials or send network requests. If ICC/CMYK/color metadata prevents a local conversion, retain the source and explain that verified color-space conversion is needed; do not discard profiles or claim color accuracy. Inspect the prepared image, and report its actual dimensions. Do not claim semantic visual QA from a technical audit.
