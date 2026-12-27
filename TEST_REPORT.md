# v3.0.0-rc.1 真实验收记录

日期：2026-12-27。Linux x86-64，Go 1.23.2。没有使用真实 API Key，没有向真实中转站发起付费图片请求。

- `go test -count=1 -v ./...`：40 个 PASS 条目（含子测试）。覆盖普通/带引号/带点号 TOML、multiline 忽略、错误配置拒绝、sole-provider 配置、密钥轮换、独立配置、变更地址拦截、URL 安全、未来 GPT 和 Gemini 模型、能力参数验证、四种响应格式解析、完整 PNG/JPEG 解码、尺寸/透明度、30 次真实本地 HTTP POST（模拟图像服务）、完成后恢复不重复发送、删除最终文件后本地恢复、429 停止、in_flight 状态、307 重定向拒绝、错误输出及参考图零请求、原图放大恢复、连接中断未知状态不重发。
- `go vet ./...`：通过。
- Windows x64/ARM64：独立 EXE 交叉编译成功，ZIP 完整性与 PE 架构已检查。Windows PowerShell 交互安装及实际 Windows 运行未在此 Linux 环境执行。仓库含 Windows CI 离线安装/升级测试；实际结果须在 GitHub Actions 确认。
- 30 张连续测试是本地模拟网关，不是实际生成质量、价格或耗时测试；使用小型测试 PNG，未测试 8K 长时间运行的内存/性能。真实 GPT/Gemini 渠道及 Windows 实机测试是稳定版发布门槛。
- 本地 Windows 预览二进制用当前环境 Go 1.23.2 编译，非当前受支持工具链的正式安全签名构建。GitHub Actions 配置使用稳定 Go 工具链重新构建；无代码签名。没有远程 CI 结果、生产稳定性认证或第三方安全审计。

限制：Codex TOML 读取是限定字段解析器，并非完整 TOML；本地配置用标准 JSON。PNG/JPEG 支持完整解码，WebP/GIF/SVG 暂不支持。未知模型高级能力、全新协议、Interactions/Responses 实际兼容、异步任务接口、并发生产、OCR 与视觉一致性认证尚需验证或实现。
