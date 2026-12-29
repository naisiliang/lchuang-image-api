# v3.0.0-rc.3 development verification

## Stable readiness local verification (2026-12-29)

Isolated branch `codex/v3-stable-readiness-review`; the clean package source used for the local archive run is commit `5e8e84a`, built with verified Go toolchain `go1.26.0 windows/amd64`. No real image/model requests, no installed Skill changes, and no Codex config/auth writes.

- `go test -count=1 ./...`: PASS. `go test -count=1 -cover ./...`: PASS, 74.4% statement coverage. `go vet ./...` and `go mod verify`: PASS.
- `python scripts/test-release-support.py -v`: 4 cases run, 2 PASS and 2 skipped because Windows symlink privilege is unavailable; no failures. The exact symlink rejection cases remain for native Linux CI.
- Windows amd64 package from the isolated archive: SHA-256 sidecar PASS; PowerShell 5.1 and PowerShell 7 smoke sequences PASS. Each sequence used synthetic config/auth, exercised bind, doctor, version, local GPT/Gemini capabilities, install, upgrade, explicit rollback, independent config, malformed config rejection, and unchanged fixture hashes. No gateway HTTP request was sent.
- Four local candidate archives built from clean commit `5e8e84a` with Go 1.26.0: Windows amd64/arm64 ZIP and Linux amd64/macOS amd64 tar.gz. Each `BUILD-INFO.json` identifies the exact source commit and reports `tracked_source_clean=true`; archive members exactly match staging inventories, the WebP encoder license is present, private/config/test paths are absent, tar executables have executable mode, and all four `.sha256` sidecars match.
- `dist/SHA256SUMS` was generated and verified locally for the four clean archives. The candidate workflow will regenerate and attach the aggregate from its clean CI artifacts. Windows ARM64 and POSIX packages were cross-built but not executed natively on this host.
- Local Windows `go test -race -count=1 ./...` was BLOCKED: the test executable exits `0xc0000139` before tests start with the installed MinGW 8.1 runtime. Prepending its runtime directory did not change the result. The Linux candidate workflow race job remains required; this host result is not counted as a test failure or pass.
- Git for Windows Bash passed `sh -n` for `install.sh`, `rollback.sh`, and `test-install-posix.sh`. POSIX installation/rollback could not execute here because the package contains Linux/macOS binaries; native Linux/macOS jobs remain required.

## Final three-platform and package workflow verification (2026-12-29)

Source commit `014a58f8133e013dda1bbd3d89e4ce007f4d1b6d` passed [Core CI run 52531999906](https://github.com/naisiliang/lchuang-image-api/actions/runs/52531999906) on `windows-latest`, `ubuntu-latest`, and `macos-15-intel`. This includes native Windows x64 and POSIX x64 install, upgrade, explicit rollback, `bind`, offline `doctor`, `version`, `capabilities`, and fixture config/auth byte comparisons. Linux race, local 100-request mock, and offline audit steps passed in Core CI.

[Candidate release run 52532043721](https://github.com/naisiliang/lchuang-image-api/actions/runs/52532043721) passed Windows package verification (amd64 and arm64), Ubuntu and macOS core/package checks, module and archive safety checks, and native POSIX installation smoke. Its `publish` job was skipped because this was a review branch, so it created no Release or tag. Windows ARM64 and Apple Silicon remain cross-build-only; they were not run natively.

The two earlier CI failures on this source increment were retained: run 52529326940/52529434568 exposed whitespace-sensitive JSON assertions, and run 52531181538/52531229239 exposed a rollback fixture whose expected bytes did not match its setup. The assertions were corrected without removing checks. Local Git Bash `-n`, formatted/compact JSON matcher cases, and the exact rollback-marker byte comparison passed before the final workflow runs. This Windows host did not execute the Linux/macOS archives locally.

No real image request, model-list query, or gateway request was made. The installed Skill remains `3.0.0-rc.2`; actual `config.toml` and `auth.json` SHA-256 values matched the recorded pre-existing hashes. No stable tag or formal Release was created.

Historical records below describe earlier source snapshots and are retained as historical evidence. Their unsupported WebP statements predate the static WebP encoder added in this source increment; current format and color behavior is documented above in `README.md` and the updated Skill references.

## Release checkout normalization follow-up

Run 52495867774 passed Go tests, vet, locked dependency checks on all three OSs; Ubuntu also passed the vulnerability scan, race and 100-request stress. Its new source cleanliness check blocked packaging. Found tracked scripts/install.cmd stored with CRLF despite .gitattributes text/eol=crlf, reproduced Git reporting a clean checkout as modified using an independent repository with the same attributes and unnormalized blob. Normalize this blob to LF in the repository; checkout remains CRLF. Preserve strict source check and expose only changed paths on failure. New full CI required to confirm that this resolves the remote packaging failure.

## Raster safety and release controls (2026-12-29)

Previous professional increment c620806: native Windows/Ubuntu/macOS Intel Core CI run 52484397973 completed successfully. New increment adds static WebP decode/input, orientation normalization and an offline prepare-image command, fail-closed ICC/CMYK transform guard, explicit public package allowlist, per-archive build inventory, module checksum verification, pinned Node 24 actions, govulncheck and candidate provenance/verified native x64 POSIX release gates. Local Go 1.23.2 verification used the older rc.2+rc.3 evidence snapshot (not the complete latest remote tree), without the newly imported WebP dependency: four targeted EXIF/metadata/prepare tests and the existing local regression suite passed. Separate fuzz command timed out before a confirmed result and is not counted. Python release staging tests 4/4 passed. Static WebP module v0.49.0 requires Go 1.26 and was not downloaded locally because this environment has no network access; native module tests, complete regression, security scanner and new packaging/attestation require remote CI. No new paid requests. No formal release has been authorized by this record: full ICC color transforms, WebP encoding, semantic visual review, native ARM runtime/install, signing and real candidate gateway verification remain incomplete.

## Professional workflow and packaging increment (2026-12-29)

Baseline development commit `8355208f57331564d6f4a1cda81d1f1e53b9c925` previously passed three-platform Core CI (run 52479986548). Added offline batch-plan, capabilities, technical audit, new optional prompt workflows, stricter pending-response guard, POSIX archive packaging and transactional installation. No new paid requests or gateway credentials used. Local Linux Go 1.23.2 source reconstructed from release/evidence archives; production source matched remote hashes before changes (including restored config and main import changes). Two pre-existing installer test sources (install_import_test.go and the later appended independent-install test in rc2_test.go) were not reconstructed locally and remain on the remote branch; the local suite is not the complete remote suite. Local go test -json -count=1 -cover ./...: 117 PASS entries including parents, one opt-in stress test skipped in that invocation; 71.7% statement coverage; go vet passed. Separate LCHUANG_STRESS_100=1 run: 100 local mock POSTs, 100 completed images, audit PASS, resume adds zero POSTs. Targeted audit detected metadata tampering, damaged image, missing reference, exact duplicates and active lock; preview and audit made no additional requests. Linux amd64 package SHA-256, extracted install/upgrade, custom Unicode paths, independent gateway, invalid/empty local config rejection, duplicate protection and unchanged config/auth passed. Darwin amd64/arm64 and Linux arm64 cross-builds succeeded. Local additional Windows cross-build command hit execution time limit before completion; not counted as pass. New Go race and native Windows/macOS checks delegated to CI. Native ARM, WebP/EXIF/ICC, automatic semantic vision certification, POSIX public distribution/rollback UX, Authenticode and live rc.3 channels remain outstanding. Windows publication gate is retained; POSIX packages are built and tested but not published by Windows release workflow. Do not claim formal stable production readiness. Existing known workflow prompts remain unchanged; pending tasks previously using the three newly recognized IDs can safely fail fingerprint revalidation and require a new reviewed plan.

## CI runner selection (2026-12-29)

Run `52365250398` attempts 1 and 2 completed Windows and Ubuntu checks successfully but cancelled macOS before any test steps. Use the documented standard `macos-15-intel` runner for native macOS core checks in both Core CI and Windows Release; retain all test assertions and publish dependencies. Also compile the Darwin ARM64 executable and test binary. This does not establish native Apple Silicon runtime compatibility; native ARM64 verification remains pending before a corresponding macOS package is represented as tested. Runner availability is not guaranteed. No release or main update is performed by this development-branch change.

## Local verification (2026-12-29)

Base: released rc.2 commit `073d97568d7f3f6ff783c5daa9857fbc75d02dab`. Existing Go implementation/test files reconciled to published source hashes. Linux amd64, Go 1.23.2. `go test -json -count=1 -cover ./...`: 111 PASS entries including parent tests, 97 leaf entries; 26 rc.3 entries, 22 rc.3 leaf entries. Statement coverage 73.3%. `go vet ./...` passed. First race attempt timed out in the local execution environment; repeat with `GORACE=atexit_sleep_ms=0` passed (22.184s). No assertion changes or test exclusions. Windows amd64/arm64 cross-builds succeeded; native Windows install is not asserted by cross-build.

- T08-like HTTP 200 with a truncated body is unknown, even if received prefix is syntactically valid JSON. Private partial bytes/hash and request ID retained; ordinary resume/recover do not resend; explicit continue-pending only sends later unsent task.
- Local fault tests: timeout after response headers, missing headers, declared over-limit, bounded copy over-limit, simulated disk writer error, empty body, HTTP 429, secret-like header redaction, corrupt or unmarked saved response, valid complete-marker recovery, old rc.2 job recovery/pending resume, independent-process lock and actual killed CLI process with stale lock. No live gateway used.
- Opt-in `LCHUANG_STRESS_8K=1 go test -count=1 -run '^TestRC3LargeNativeImage$' -v ./cmd/lchuang-image`: 4096x4096 and 8192x8192 synthetic uniform PNG unchanged delivery both passed; measured max resident size 276116 KiB for command. Not representative of real complex images, transforms or continuous 8K production.
- User's earlier live acceptance across rc.1/rc.2: 8 requests, 7 delivered images, 1 unknown (T08); no live rc.3 validation or new paid requests. Exact gateway-side cause of T08 remains unresolved. No raw private evidence committed.
- New code is still a candidate. Cross-platform GitHub CI, actual rc.3 Windows install/upgrade and any user-authorized live verification must be checked separately. Authenticode, WebP/EXIF/ICC, automated identity QA, generic provider-side recovery and unattended production remain unverified/not implemented as applicable.

---

## Historical rc.2 verification

# v3.0.0-rc.2 验收记录

## Windows Unicode 绑定专项验收（2026-12-28）

- [GitHub Windows 诊断运行 52246166933](https://github.com/naisiliang/lchuang-image-api/actions/runs/52246166933)，提交 `66f095094adac9403dccf1a97fd428fb0a0cd744`，全部步骤通过。PowerShell 5.1 旧默认编码读取中文配置/认证路径均不匹配，显式 UTF-8 读取均匹配；PowerShell 7 两种读取均匹配。确认安装器旧绑定读取编码为本次升级失败根因。
- 原始及独立进程安装序列分别在 PowerShell 5.1 和 7 上通过，共四次完整 Windows 安装冒烟测试。包括校验 ZIP 后解压、普通安装与升级、中文路径恢复、独立配置安装与升级、错误配置拒绝及旧安装保留。仅将已验证的安装器及原始冒烟测试修复纳入 main；诊断分支保留为证据。正式 main CI 与 Release 结果以对应运行记录为准，真实用户机及付费渠道验收仍待完成。

## 2026-12-28 Windows 发布修复复验

- 本地 Linux / Go 1.23.2：全量 `go test -count=1 -v ./...` 共 85 个 PASS 条目（含父级、子测试及辅助入口）；`go vet ./...`、`go test -race -count=1 ./...` 通过；语句覆盖率 71.9%。
- 保留上一轮独立配置 CLI 测试，纳入经复核的 16 个末级回归用例；新增明确指定本地 JSON 的 CLI 导入测试：中文/空格路径、BOM/CRLF、缺失 Codex 文件、缺失/重复 JSON、未授权拒绝、原始字节保存及重新绑定。
- Windows x64/ARM64 交叉编译与 ZIP 校验通过。新增 Windows CI 从已校验的 ZIP 解压执行 PowerShell 5.1/7 安装、独立配置升级、失败回滚测试；远程执行结果以 GitHub Actions 为准。当前本地没有 Windows/PowerShell 环境，未将交叉编译当作 Windows 安装成功。
- rc.1 用户验收曾成功调用 GPT Image 与 Gemini 各一次；该证据不替代 rc.2 的真实渠道验收。本次没有发送真实付费请求。

以下为较早的 rc.2 验收基线，保留作为历史记录。

日期：2026-12-27。本地 Linux x86-64，Go 1.23.2。基于 GitHub rc.1 `8ba9891501abf052b1c33f6181f09141da9de008`，37 个文件哈希一致的源码进行开发。没有使用真实 API Key 或真实付费图片接口。

## 本地测试

- `go test -count=1 -v ./...`：64 个 PASS 条目（含子测试及 CLI 测试辅助入口，不等于 64 个独立场景）；原有 40 个条目全部保留通过，并增加回归测试。
- `go test -count=1 -cover ./...`：核心语句覆盖率 70.0%（rc.1 复审时为 57.9%）。覆盖率不是生产成功率。
- `go vet ./...`、`go test -race -count=1 ./...`：通过。
- P0 回归：64×64 响应不再被标为原生 4K（GPT 与 Gemini）；明确的 4K 档位不会被小的最终交付尺寸覆盖；旧任务本地恢复不发新 POST、旧 pending 需显式迁移；新 schema 与软件版本分离；批量 false/空数组/空字符串覆盖；请求指纹变化阻止续发（prompt/quality/reference order/mask/resize 等）；最终图片丢失/损坏状态不再计为 completed；保存的响应哈希不符拒绝恢复。
- 兼容及安全：Gemini v1 discovery 和有界分页；未知 GPT/Gemini 的高级档位需注册能力；密钥轮换不改变请求指纹；Retry-After 安全字段；inline TOML provider/profile；重复 JSON 字段拒绝；CLI 子进程参数、JSON 输出、退出码及本地恢复测试。
- 原 30 次连续本地 HTTP POST 模拟、未知请求不重发、429 停止、重定向拒绝、图片完整性、网关/密钥安全继续通过。
- Windows x64/ARM64 交叉构建及 ZIP/PE 架构检查见本次发布归档。新增 Windows CI 测试覆盖保留安装绑定、独立配置首次安装；实际 Windows 自动化结果以 GitHub Actions 为准。Release 需通过 Windows 安装冒烟和 Linux/macOS 核心测试才发布。

## 尚未完成的稳定版门槛

真实 Windows 10/11 用户机 Codex 调用、ARM64 真机、真实 GPT/Gemini 生图和编辑、真实中转模型参数验证、4K/8K 长期内存/性能和 30 张实际付费生产、视觉质量与产品一致性、独立安全审计及签名均未验收。小图本地模拟不代表真实图像质量或计费。Go 本地构建使用 1.23.2；GitHub 发布工作流使用稳定工具链。候选版仍保持 prerelease。

完整通用 TOML、会话 CLI 覆盖、WebP/GIF/SVG、自动 OCR、专业图像合成、并发生产、异步任务接口及未知新协议仍不属于稳定功能。Gemini 档位检查为保守长边下限和比例检查，并非所有型号的精确原生规格表或光学质量认证。rc.1 没有历史请求指纹，迁移只能验证现有计划并明确授权，无法追溯证明旧提示词未曾修改。


## Retry-enabled candidate Core CI (run 52559999371)

GitHub confirmed attempt 2 completed successfully for source 0c57ec01fd0851494b2da5f0f7194cc9d9527719. Windows, Ubuntu and macOS Intel all passed Go regression tests, vet, locked module/package safety and coverage runs. Ubuntu additionally passed govulncheck, race and the 100 serial mock requests/audit test. Linux and macOS native POSIX package smoke tests and Windows amd64 PowerShell 7 archive smoke passed; macOS ARM64 executable and tests cross-compiled. The earlier cancelled macOS runner never reached setup. New retry tests include two temporary failures then success, exhaustion with final HTTP cause, truncated/empty response recovery, auth rejection, no-retry, per-item batch retry and historical non-replay. These are mock tests, not live gateway results. Candidate publishing, exact new installed build acceptance and live visual review remain separate gates. No paid requests were made.
