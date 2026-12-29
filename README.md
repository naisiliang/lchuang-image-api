# lchuang-image-api · v3.0 PRO (release candidate)

Codex 生图 Skill：GPT Image + Gemini/Nano Banana 双引擎，动态模型名称、独立或继承网关、可恢复批量任务、专业提示词与图片质检。Windows 独立 Go 可执行文件，无须 Python/SDK/Go 运行环境。

**当前为 v3.0.0-rc.3 验收候选版源码。** rc.3 保留 rc.2 的配置及任务兼容机制，重点增强响应中断诊断、有界部分响应保留、已验证响应的本地恢复和防重复提交。rc.2 真实验收累计 8 次请求（跨 rc.1/rc.2），7 张交付、1 次结果未知；rc.3 的真实渠道和生产稳定性仍须单独验证。自动化测试不等于用户本机 Codex 或真实中转站通过。请先用测试渠道验收。默认模型按原要求保留 `gpt-image-2`，网关必须实际支持；新模型按精确 ID 透传，不承诺未知高级参数或全新协议。不要用此工具向未经授权的服务发送凭证。

## 下载与安装（Windows 10/11）

- [GitHub Releases（预发布安装包）](https://github.com/naisiliang/lchuang-image-api/releases)：选择已实际发布的 `v3.0.0-rc.3` 的 Windows ZIP 及同名 `.sha256`。如果首次构建尚未完成，查看 [Actions](https://github.com/naisiliang/lchuang-image-api/actions)，不要把源码 ZIP 当成二进制发布包。
- [开发源码](https://github.com/naisiliang/lchuang-image-api/tree/main)：用于审查、开发和编译。



1. 从可信 Release 下载 Windows `amd64`（Intel/AMD x64）或 `arm64`（ARM Windows）ZIP，核对 `.sha256`。解压后双击 `install.cmd`。不要下载 GitHub 自动生成的 Source code ZIP 用于安装。
2. 先选择真实 Skills 父目录，再输入 Codex `config.toml` 或目录，可自定义 `auth.json` 和 provider；升级默认沿用已有绑定。独立网关用户可在安装校验菜单选择 C 导入本地 JSON，或使用 `install.ps1 -LocalConfigPath PATH`。安装器默认优先升级已有 `.codex/skills/lchuang-image-api`；新安装建议 `~/.agents/skills`，也可直接指定真实 Skills 父目录。不要同时装两份同名 Skill。
3. 确认显示的完整网关 URL 和密钥来源；只对可信网关输入 `YES`。安装不联网、不扣费，不改 Codex 配置。旧 Skill 移到 Skills 目录之外备份；本地独立配置和用户模型表保留。
4. 重开 Codex 会话。直接输入：

```text
使用 $lchuang-image-api 生成一张海边日落图，16:9。
使用 $lchuang-image-api，模型 gemini-nano-banana-3，生成一张手机宣传海报，9:16，4K。
使用 $lchuang-image-api，模型 gpt-image-2.5，为上传的产品生成6张详情图，统一参考，禁止编造规格。
```

如果 Codex 未自动发现 Skill，显式使用 `$lchuang-image-api`，并核对安装父目录。Codex 沙箱可能需要批准实际图片请求的网络访问。

## 从 GitHub 拉取并安装（包括 Codex）

Windows PowerShell（需要 Git；不需要 Go 或 Python；候选 Release 资产必须已发布）：

```powershell
git clone https://github.com/naisiliang/lchuang-image-api.git
cd lchuang-image-api
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\install-from-github.ps1
```

脚本从本仓库固定版本的 Release 下载与你的 Windows 架构对应的安装包和 SHA-256，先校验再解压，明确确认后启动交互安装。校验值来自同一发布仓库，用于完整性检查，不等同于独立代码签名。使用 Codex 时，也可以直接发送：

```text
请从 https://github.com/naisiliang/lchuang-image-api 拉取 lchuang-image-api，先阅读 README 和安装脚本，按 GitHub 安装方式下载并校验 Windows Release；由我确认网关与配置目录后完成安装。不要显示或复制 API Key，不要修改 Codex 的 config.toml 和 auth.json。
```

如果 Release 尚未生成，可使用下面的开发构建方式自行编译。单独复制 `skill/lchuang-image-api` 或仅使用通用 skill-installer 拉取目录不会包含独立 EXE，因此不能直接生图。必须完成发布包安装。升级时重新运行安装器，它会保留本地配置并备份上一版本。

## 配置和协议

默认每次读取绑定的 Codex `config.toml` / `auth.json`（或 provider `env_key`）。不用重复填 Key。高级用户把 Skill 内 `config.example.json` 复制为 `config.local.json`，按需设置 `gateway` 或 `providers.openai/gemini` 的 URL、Key 环境变量、协议等。JSON 空值继承 Codex；独立地址不能静默继承不匹配的密钥，需专属 Key 或明确 `reuse_codex_key:true` 并重新确认。配置文件不要提交 Git。地址变化执行手动 `bind`，仅换密钥无需重装。

- GPT Images `/v1/images/generations`、`/v1/images/edits`（默认 GPT）。Gemini `/v1beta/models/{id}:generateContent`（默认 Gemini）。兼容网关可选 `gemini-v1` 或 `openai`，显式实验协议 `gemini-interactions`、`openai-responses` 需本地配置。
- 新 `gpt-image-*` 与 Gemini 图像类 ID 自动识别；任意中转别名可注册 `registry/user-models.json` 或显式指定 `--family/--protocol`。模型列表不是能力认证，未知高级参数应提前注册已验证能力。
- `doctor` 和 `plan` 不联网；`models` 只在用户要求时查询模型列表。请求失败不会自动换接口或模型。

详细：[`configuration.md`](skill/lchuang-image-api/references/configuration.md)、[`usage.md`](skill/lchuang-image-api/references/usage.md)、[`guide.md`](skill/lchuang-image-api/workflows/guide.md)。

## 专业生产流程

一次 `run --n N` 或 `batch --plan FILE`（参考 [`examples/batch.json`](examples/batch.json)，图片文件需自己提供）最多创建100个串行单图任务。共享产品参考图复制到任务快照并校验哈希，发请求前检查路径、容量和参数，持久化状态。网络中断不自动重试已发送的请求；`recover` 处理已收到的响应，`resume` 仅执行尚未发送且请求指纹一致的任务。rc.1 已接收响应可直接恢复；旧版未发送任务需审阅 manifest 后手动 `migrate --job DIR`（无网络），再 resume。`retry` 必须人工确认并另建任务，先核对扣费。保留原始图片、最终图片、真实尺寸/透明度/哈希/重复提示、`manifest.json`、`report.json` 和缩略对照图（最多36张）。视觉一致性、文案、产品结构仍需实际查看或人工复核，不冒充 OCR/视觉自动认证。

PNG/JPEG 全图解码验证；显式 `--size` 可局部后处理到目标像素，默认 pad 不裁切、不放大。若需要放大，先保存原图并提示，用户授权才使用 `recover --job DIR --allow-upscale`，从已保存响应恢复，无需重新生图。原生分辨率档位与本地处理像素分开报告；显式 GPT 档位核对实际请求像素，Gemini 档位按保守像素下限与原生比例核对（并非光学质量认证）。原生不达标标记 needs_review，即使局部处理达到了最终尺寸。静态 WebP 可作为输入或网关原始响应，解码后交付 PNG/JPEG；不提供 WebP 编码，不支持动画 WebP/APNG/GIF/SVG。异步任务查询、模型新协议、自动产品合成/OCR、并发批量尚不属于稳定功能。

## 开发与发布

开发环境 Go 1.26+；静态 WebP 解码使用固定 `golang.org/x/image v0.49.0` 和 `go.sum`，构建需校验模块。终端用户仍无须安装 Go/Python。`go test ./...`、`go vet ./...`、`python scripts/package.py --arch amd64`，ARM64 改 `--arch arm64`。Python 仅用于开发打包，用户不需要。Linux/macOS 开发分支已新增预编译 tar.gz 打包与 POSIX 安装脚本；公开发行及实机验证以对应 CI 为准。Windows CI 和发布工作流已准备，实际运行结果以 GitHub Actions 为准。GitHub Release workflow 在 main 首次提交新候选版本或推送版本标签后构建 Windows ZIP 与 SHA-256，并标记 prerelease；现有同名 Release 不覆盖。发布前应运行真实 GPT/Gemini 单图、编辑、至少30张连续任务、Windows 10/11 安装升级验收。

维护者：本仓库日常开发使用分支和 Pull Request，合并 main 前查看 CI。发布新候选版时只更新 `skill/lchuang-image-api/VERSION`（Go 编译嵌入，安装时校验执行器版本），在 main 触发发布工作流；不要覆盖已有 Release。另有 `scripts/publish-github.ps1` 供将源码发布到自己的新仓库（详见 PUBLISH_GITHUB.md）。公开前检查 MIT 许可及源码，不包含本机配置、密钥、图片或日志。不会自动下载安装未知代码。回滚/卸载使用发布包 `rollback.ps1`（先关闭 Codex）。

License: MIT. Go runtime notice in GO-LICENSE.txt; WebP decoder license in X-IMAGE-LICENSE.txt. Security limitations: [SECURITY.md](SECURITY.md). Test scope: [TEST_REPORT.md](TEST_REPORT.md).

### rc.3 响应异常与专业工作流

HTTP 200 不等于图片交付成功。新版记录响应头、接收字节数、阶段耗时及错误分类；最多保留 128 MiB 的私有部分响应，绝不自动重发未知任务。仅对完整标记及哈希验证一致的响应执行本地恢复。详见 [可靠性和账单核对](skill/lchuang-image-api/references/reliability.md) 与 [专业产品系列工作流](skill/lchuang-image-api/workflows/product-series.md)。不要将响应文件、密钥或私有任务直接提交到 GitHub。

### 专业离线预检与技术审核

- `batch-plan --plan FILE`：逐项验证批量计划、模型路由、参考图、费用请求数量及布尔参数，不发送网络请求。
- `capabilities --model ID`：查看本地能力配置，未知兼容模型使用保守配置，不代表网关已支持该模型。
- `audit --job DIR`：独立验证任务记录、响应与图片哈希、真实像素、透明度及原生图片，发现缺失或异常返回 REVIEW。视觉审核仍需实际查看图片，不自动重复付费。

### Linux / macOS 开发安装包（候选功能）

维护者可用 `python scripts/package-posix.py --os linux --arch amd64`（macOS 为 `--os darwin`，ARM 为 `--arch arm64`）构建预编译 tar.gz。用户使用已核验来源和 SHA-256 的对应架构包，解压后执行：

```sh
sh ./install.sh --skills-dir "$HOME/.agents/skills" --config "$HOME/.codex"
```

升级已有安装时指定相同 Skills 父目录并省略 `--config`、`--auth`、`--image-provider`，以保留原绑定。可选 `--local-config /path/config.local.json` 导入独立网关。仅脚本化且已核对实际网关时才使用 `--approve-gateway`。安装器在同一文件系统暂存，离线 bind/doctor 后切换，保留旧版至 Skills 目录之外的 `.lchuang-backup.*`。先关闭 Codex 及运行中的图片任务；发生失败不要删除备份或强行清锁。没有原生 ARM 运行验收的包仅视为交叉编译产物。当前 GitHub Release 仍以 Windows 为公开发行目标，不能把开发打包产物当成已经发布的正式版本。

### 图片方向、格式与色彩安全

`prepare-image --input ORIGINAL --output NEW.png`（离线）校验静态 PNG/JPEG/WebP，按 EXIF 的八种方向归正，保存到新文件，不覆盖源文件或已有目标。也可以选择 `.jpg`，JPEG 会合成白底并失去透明度。参考图若带非正常 EXIF 方向，先归正副本并重新对齐遮罩，不会悄悄修改请求快照。原生尺寸记录编码原图的宽高；方向归正是本地变换，不冒充原生输出。

ICC 或未明确 sRGB 的 PNG 色彩元数据、CMYK 等需要经过真实色彩管理的图片，原样交付保留原字节；需要重新编码、缩放或方向变换时停止并保留原图，不做未经验证的色彩转换。本地工具尚不具备完整 ICC→sRGB 色彩空间转换或 WebP 编码能力，不保证 CMYK、印刷色、HDR 或相机色彩的准确性。需要这些能力时先用经验证的色彩管理软件生成新副本。不要假定同格式原样交付会去除 GPS/EXIF 隐私信息。

### 候选版发行安全

新版打包仅复制明确列出的公开文件，生成 `BUILD-INFO.json`（构建提交、Go 工具链、模块版本、文件哈希），拒绝符号链接及非预期归档成员。Go 模块校验、固定版本漏洞扫描、完整平台测试及归档校验是发布门槛。发布工作流计划提供 Windows x64/ARM64、经原生安装测试的 Linux x64 与 macOS Intel 归档及 SHA-256，并使用 GitHub artifact attestation 验证来源。具体可下载资产及证明以实际 Release 为准；Apple Silicon/Linux ARM64 未完成原生运行验收，不宣称已发行。使用 `gh attestation verify ARCHIVE --repo naisiliang/lchuang-image-api` 检查实际存在的构建证明；这不是 Authenticode 签名。正式版本仍需独立最终验收，候选版本工作流不自动标记稳定版。
