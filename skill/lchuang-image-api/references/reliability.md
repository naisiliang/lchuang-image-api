# Receiving responses, recovery and billing reconciliation (rc.3)

Normal generation and editing use the existing serial `run` / `batch` workflow. No new credentials or configuration are required. The default 300-second total HTTP timeout and 128 MiB response limit have not been increased. A received HTTP 200 is not a completed image.

## Local status and recovery

- `status --job DIR` checks the job under its exclusive lock and reports completed, pending, unknown and review states. `report.json` includes an explicit `unknown` count plus `status_counts`.
- `state.json` and `report.json` may include `response_evidence`: start/header UTC times, declared length (if known), bytes read and written, SHA-256, `body_complete`, and stable `error_code`. `header_ms` includes request journaling and time to headers; `body_ms` measures body copy, including writes; `sync_close_ms` measures file sync/close; `commit_ms` measures verified promotion; `receive_ms` is elapsed receive work, not pure network latency; `processing_ms` is the latest local processing attempt. Zero can mean not measured or less than 1 ms. On abrupt process exit, `partial_on_disk_bytes` is the observed file size, not proof of complete transport.
- `.response-partial` is a private, bounded file in the task directory (up to 128 MiB; one per task). It may contain incomplete private image data or gateway content. Do not display, upload, parse as a completed result, or share it by default. The file is retained if the body is interrupted, storage fails, or the cap is exceeded; its presence blocks a new POST. A declared oversized response is rejected before saving a body. If storage itself is unavailable, retention cannot be guaranteed.
- A fully received, synced body receives a completion marker and SHA-256 before promotion to `response.json`. If a process stops between those steps, `recover --job DIR` verifies the recorded size and hash and completes locally. A partial without the marker, a mismatched hash, or a manually renamed incomplete file cannot be promoted. A valid-looking JSON prefix alone is not proof of complete transport. A complete body is not proof of an image until parsing, full decode and requested delivery checks succeed.
- `recover` never submits a paid image POST. An explicitly enabled external-image URL response may require a separate unauthenticated GET as before. `resume` can submit ONLY never-sent pending tasks with matching approved plans; use `--continue-pending` only after explicit user approval to process unrelated pending tasks after a failed/unknown task. It never resends that task. `retry` creates a NEW paid job and requires human confirmation after billing reconciliation. Do not invoke automatically.
- A stale `.job-lock` is only cleared after confirming the original process is no longer running. Never bypass the lock to force delivery. Process-kill behavior is tested; power loss, external file tampering and storage-device failure are not equivalent guarantees.
- The current reader supports rc.2 job schema and legacy rc.1 recovery. Older executors may refuse new rc.3 state fields; keep the new executable for new jobs if rolling back. A rollback is not a job migration.

## Error categories and what to do

| Category (`response_evidence.error_code`) | What to check |
|---|---|
| `request_timeout`, `request_interrupted`, `request_unexpected_eof` | Request failed before headers; upstream outcome may still be unknown. |
| `body_timeout`, `body_unexpected_eof`, `body_interrupted`, `body_no_progress`, `body_length_mismatch`, `body_empty` | Check gateway upstream completion, proxy/client disconnect and received byte count. |
| `declared_response_too_large`, `response_too_large` | Compare declared/actual bytes and expected model output. Do not blindly increase limits. |
| `storage_open_failed`, `storage_write_failed`, `storage_sync_failed`, `storage_close_failed`, `storage_commit_failed` | Check free space, permissions, file-system errors, antivirus/file locks. `copy_error_code` preserves a separate copy failure where available. |
| `http_status` | Inspect HTTP code and safe Retry-After; an HTTP error is not proof of no charge. |

For `unknown`, keep task and reference hashes, request ID (if present), model, gateway, UTC timestamps, HTTP status and byte counts. Ask the gateway operator to check request and billing logs; do not include API keys, private prompts or raw bodies in a public issue. If the gateway provides an authenticated result lookup, use only its documented, user-authorized lookup with appropriate credentials. This version does not invent a generic result lookup or replay requests. If no trustworthy complete local response or provider-side result exists, the image may be unrecoverable. Upgrading cannot recreate a previously discarded response. Only the gateway can confirm whether it billed the request.

## Retention

Keep original task records until billing and deliverables are reconciled. Partials are never automatically deleted; they are bounded per task, and total disk use grows with retained jobs. Archive or delete a whole closed job only with user authorization. Never delete a response, state or manifest in order to force a resend. Private responses may contain provider-echoed material; exclude `response.json`, `.response-partial`, authentication/configuration files and other private output from public logs and reports. Use sanitized metadata only.
