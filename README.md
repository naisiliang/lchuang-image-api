# lchuang-image-api · v3.0.0

Codex 生图 Skill：GPT Image + Gemini/Nano Banana 双引擎，动态模型名称、独立或继承网关、可恢复批量任务、专业提示词与图片质检。Windows 独立 Go 可执行文件，无须 Python/SDK/Go 运行环境。

**v3.0.0 正式版源码以通过功能验收的 RC.4 为基础。** 实际安装请以 GitHub 已发布的版本及校验文件为准。RC.4 累计真实验收13项任务、12张技术交付、15次图片POST（含2次自动重试）、11张视觉通过；原三次503失败及一张历史待审核均保留。补充主图与已交付的两图组成逻辑产品系列，不等同于原批次一次性成功。自动化与小样本实测不保证网关始终可用。默认模型为 `gpt-image-2`；兼容模型按精确 ID 透传，但未知高级参数与新协议不作能力保证。不得向未授权网关发送凭证。详见 [最终验收门槛](FINAL_ACCEPTANCE.md) 和 [真实网关验收计划](REAL_GATEWAY_ACCEPTANCE_PLAN.md)。

## 下载与安装（Windows 10/11）

完整安装、升级、回滚和离线 doctor 步骤见 [INSTALL.md](INSTALL.md)。

- [GitHub Releases（安装包）](https://github.com/naisiliang/lchuang-image-api/releases)：选择已实际发布的 `v3.0.0` 的 Windows ZIP 及同名 `.sha256`。如果正式版尚未发布，继续使用已发布的 RC.4 或查看 [Actions](https://github.com/naisiliang/lchuang-image-api/actions)，不要把源码 ZIP 当成二进制发布包。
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

Windows PowerShell（需要 Git；不需要 Go 或 Python；对应 Release 资产必须已发布）：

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

一次 `run --n N` 或 `batch --plan FILE`（参考 [`examples/batch.json`](examples/batch.json)，图片文件需自己提供）最多创建100个串行单图任务。每个输出根最多保留100个任务，每个任务目录最多2 GiB；超限会停止写入，不会自动删除历史记录。共享产品参考图复制到任务快照并校验哈希，发请求前检查路径、容量和参数，持久化状态。新建 `run` / `batch` 默认每张图片最多自动重试两次（共三次尝试），成功立即停止；可用 `--no-retry` 关闭。网络中断、可恢复的 HTTP 错误和部分无效图片响应可以重试，原模型、参数、参考图与网关必须一致。明确的参数、鉴权、权限、本地存储、安全限制等错误直接报告，不盲目重试。每次失败原始证据单独保存在 `.attempts/`，最终 `report.json` 的 `attempts` 记录次数、状态及原因。`recover` 处理完整已收响应，`resume` 仅执行可验证的尚未发送任务；历史 unknown 不自动重放。`retry` 必须人工确认并另建任务。任务保留原始图、最终图、尺寸/透明度/哈希、`manifest.json`、`report.json`、`quality-report.json` 和缩略对照图（最多36张）。

PNG/JPEG/静态 WebP 全图解码验证。交付支持 PNG、JPEG 和静态无损 WebP；动画 WebP、APNG、GIF、SVG 不支持。显式 `--size` 可局部后处理到目标像素，默认 pad 不裁切、不放大。若需要放大，先保存原图并提示，用户授权才使用 `recover --job DIR --allow-upscale`，从已保存响应恢复，无需重新生图。原生分辨率档位与本地处理像素分开报告；原生不达标保持 `needs_review`，即使最终像素匹配。ICC、显式 sRGB、非 sRGB PNG 色彩元数据和 CMYK 输入只允许原字节不变的交付；任何会重编码、缩放或归正的操作都会拒绝并保留源图。当前没有 ICC 转换引擎，也不认证未标记 RGB 的色彩准确性。视觉质量报告默认 `needs_review`；人工查看图片后可提交与已验证图片 SHA-256 绑定的九项评分，达到每项至少 8/10 才能记录 `pass`。异步任务查询、新协议和并发批量不属于已验证能力。

## 开发与发布

开发环境 Go 1.26+；静态 WebP 编解码使用锁定的纯 Go 依赖，安装用户不需要 Go、Python 或外部图像环境。正式支持矩阵为 Windows x64、Linux x64、macOS Intel；Windows ARM64 为实验性交叉构建；每个归档含 `BUILD-INFO.json`，外部 `.sha256` sidecar 校验归档，Release 聚合 `SHA256SUMS`。本地包不能证明原生运行通过，平台安装结果以精确提交的 GitHub 工作流为准。维护者命令和发布门槛见 [FINAL_ACCEPTANCE.md](FINAL_ACCEPTANCE.md)。正式版由获批的匹配标签触发安全发行。

维护者：开发与检查在隔离分支完成；发布候选包需通过精确提交上的 Core CI 和 Verified release 工作流。Windows 使用 `rollback.ps1`，Linux/macOS 使用 `rollback.sh`；回滚前停止 Codex 和图片任务，并保留任务目录。稳定版 tag 只能在全部门槛通过及维护者批准后创建。

License: MIT. Go runtime notice in `GO-LICENSE.txt`; `golang.org/x/image` license in `X-IMAGE-LICENSE.txt`; WebP encoder license in `NATIVEWEBP-LICENSE.txt`. Security limitations: [SECURITY.md](SECURITY.md). Test scope: [TEST_REPORT.md](TEST_REPORT.md).

### rc.3 响应异常与专业工作流

HTTP 200 不等于图片交付成功。新版记录响应头、接收字节数、阶段耗时及错误分类；每次尝试最多保留 128 MiB 的私有部分响应。新任务允许在有界策略内重新生成，历史 unknown 不自动重发；网络中断后重试可能产生新的上游图片。仅对完整标记及哈希验证一致的响应执行本地恢复。详见 [可靠性和账单核对](skill/lchuang-image-api/references/reliability.md) 与 [专业产品系列工作流](skill/lchuang-image-api/workflows/product-series.md)。不要将响应文件、密钥或私有任务直接提交到 GitHub。

### 专业离线预检与技术审核

- `batch-plan --plan FILE`：逐项验证批量计划、模型路由、参考图、初始及最大请求数量及布尔参数，不发送网络请求。
- `capabilities --model ID`：查看本地能力配置，未知兼容模型使用保守配置，不代表网关已支持该模型。
- `audit --job DIR`：独立验证任务记录、响应与图片哈希、真实像素、透明度及原生图片，发现缺失或异常返回 REVIEW。视觉审核仍需实际查看图片，不自动重复付费。

### Linux / macOS 安装包

维护者可用 `python scripts/package-posix.py --os linux --arch amd64`（macOS 为 `--os darwin`，ARM 为 `--arch arm64`）构建预编译 tar.gz。用户使用已核验来源和 SHA-256 的对应架构包，解压后执行：

```sh
sh ./install.sh --skills-dir "$HOME/.agents/skills" --config "$HOME/.codex"
```

升级已有安装时指定相同 Skills 父目录并省略 `--config`、`--auth`、`--image-provider`，以保留原绑定。可选 `--local-config /path/config.local.json` 导入独立网关。仅脚本化且已核对实际网关时才使用 `--approve-gateway`。安装器在同一文件系统暂存，离线 bind/doctor 后切换，保留旧版至 Skills 目录之外的备份。先关闭 Codex 及运行中的图片任务；发生失败不要删除备份或强行清锁。平台能力以实际发布资产和原生工作流结果为准，不把交叉编译产物当作运行验收。

### 图片方向、格式与色彩安全

`prepare-image --input ORIGINAL --output NEW.png`（离线）校验静态 PNG/JPEG/WebP，按 EXIF 的八种方向归正，保存到新文件，不覆盖源文件或已有目标。也可以选择 `.jpg`，JPEG 会合成白底并失去透明度。参考图若带非正常 EXIF 方向，先归正副本并重新对齐遮罩，不会悄悄修改请求快照。原生尺寸记录编码原图的宽高；方向归正是本地变换，不冒充原生输出。

ICC、显式 sRGB、非 sRGB PNG 色彩元数据和 CMYK 图片原样交付时保留原字节；重新编码、缩放或方向变换会停止并保留原图。不会通过剥除 profile 冒充色彩转换。PNG/JPEG/WebP 输出目前不提供 ICC→sRGB 或 CMYK→RGB 转换；无 profile 的 RGB 像素也不代表已校准 sRGB。需印刷、HDR 或相机色彩准确性时，应先由经验证的色彩管理工具生成新副本。原样交付可能保留 EXIF/GPS 隐私元数据。

### WebP 和人工视觉审核

输出 `.webp` 使用本地静态无损 WebP 编码器；透明通道由离线回归覆盖。动画 WebP、APNG、GIF 不会被降格成静帧。图片结构、产品一致性、文字和商业可用性由人查看，随后可运行 `review --job DIR --task TASK-ID --review-file review.json`。报告默认 `needs_review`，并核对审核时与当前产物一致的 SHA-256。

### 发行安全

新版打包仅复制明确列出的公开文件，生成 `BUILD-INFO.json`（构建提交、Go 工具链、模块版本、文件哈希），拒绝符号链接及非预期归档成员。Go 模块校验、固定版本漏洞扫描、完整平台测试及归档校验是发布门槛。发布工作流构建 Windows x64/ARM64、经原生安装测试的 Linux x64 与 macOS Intel 归档及 SHA-256，并使用 GitHub artifact attestation 验证来源。具体可下载资产及证明以实际 Release 为准；Apple Silicon/Linux ARM64 未完成原生运行验收，不宣称已发行。使用 `gh attestation verify ARCHIVE --repo naisiliang/lchuang-image-api` 检查实际存在的构建证明；这不是 Authenticode 签名。Windows EXE 未做 Authenticode 签名，macOS 未做 Developer ID 签名或公证。正式版本仅在维护者批准后从匹配标签发行。

### rc.4 实测修复

`--resolution` 是原生分辨率档位，不等于精确像素。GPT 返回同构图比例、宽高均不低于所请求档位的图片时，接受并如实记录请求尺寸与实际原生尺寸的差异；默认保留较大的原图。低于档位或比例异常仍需审查。`--size` 是明确的最终像素目标，采用默认不裁切、不放大的本地处理；`--resize native` 的 GPT 原生尺寸要求仍为严格匹配。不得通过放大冒充原生档位。

新任务将 `max_attempts` 写入 manifest，`resume` 对未发送且无任何尝试证据的任务继承三次尝试上限或 `--no-retry` 的单次上限。旧任务未记录重试策略时仍采用单次；已提交的 unknown 和已有尝试归档的 pending 不自动重放。生图核心变更后须进行对应回归与真实网关复验。
