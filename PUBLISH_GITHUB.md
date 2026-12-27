# 发布到自己的 GitHub 公共仓库

本源码归档包含 MIT 许可、Go 源码、Skill、Windows 安装器、测试和 GitHub Actions，不包含实际 API Key、用户 Codex 文件或生成图片。官方项目仓库： https://github.com/naisiliang/lchuang-image-api 。下列步骤用于维护者自行创建其他仓库或镜像，不是普通用户安装步骤。发布前审阅许可和源码。

## 方法 A：一键建仓、提交、触发候选版 Release

在 Windows 安装 Git 和 GitHub CLI（gh），登录自己的账号：

```powershell
gh auth login
```

将 **源码 ZIP** 解压到新目录，在该目录 PowerShell 执行：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\publish-github.ps1 -PublishTag
```

脚本读取登录账号，显示即将创建的公开仓库名，要求输入 `PUBLISH`。只提交源码白名单，不提交本地配置、认证文件、生成图片、日志、二进制文件。需要 Git 已配置提交者身份。标签 `v3.0.0-rc.2` 触发 Windows x64/ARM64 构建及 x64 Windows 离线安装测试；通过后 Release workflow 上传 ZIP 与 SHA-256，并标为 prerelease。若失败，先检查日志，不要宣传为稳定版。

## 方法 B：网页创建空仓库再推送源码

打开 https://github.com/new ，创建 `lchuang-image-api`，选择 Public，不初始化 README、许可证或 .gitignore。在干净源码包根目录执行：

```powershell
git init -b main
git add .
git diff --cached --name-only
git diff --cached --check
git commit -m "Initial lchuang-image-api v3.0.0-rc.2"
git remote add origin https://github.com/YOUR_ACCOUNT/lchuang-image-api.git
git push -u origin main
git tag v3.0.0-rc.2
git push origin v3.0.0-rc.2
```

替换 `YOUR_ACCOUNT`；检查暂存文件，不在已有其他项目仓库执行。仓库已存在则使用正常 Git 流程，勿覆盖无关内容。

## 用户下载入口

成功发布后分享仓库 Releases 页面和对应 Windows ZIP 资产，不要将源码 ZIP 当作安装包。候选版保留预发布标记；真实中转站、Windows 实机验收后再发布稳定标签。长期维护应更新 Go 受支持版本、核对 GitHub Actions 第三方依赖、考虑代码签名和安全审核。
