# v3.0.0-rc.2 验收记录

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
