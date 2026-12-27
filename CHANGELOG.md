# Changelog

## 3.0.0-rc.1 — release candidate

Replaces the duplicated v2.5 PowerShell/Python API code with a single standalone Go client. Adds inherited/optional per-family configuration, explicit full gateway approval, model registry plus dynamic GPT Image and Gemini names, serial journaled jobs, hashed reference snapshots, bounded streamed response storage, deterministic PNG/JPEG integrity and pixel processing, raw recovery, 12 prompt workflows, quality reports/contact sheets, transactional staged install and backup, and source release/CI workflows.

Important limits: not yet real-gateway or Windows machine certified; PNG/JPEG only; scoped Codex TOML parser; advanced Gemini Interactions and OpenAI Responses adapters are explicit/experimental. Model names do not certify upstream availability. No automatic paid retries or provider fallbacks. The default remains `gpt-image-2`; the user may change it via local configuration if the gateway retires that model.

## GitHub distribution

Repository initial publication adds a checked, version-pinned Windows installer downloader and a main-branch prerelease workflow. Core behavior is unchanged.
