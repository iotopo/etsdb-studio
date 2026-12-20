# 发布指南

仓库通过 `.github/workflows/release.yml` 在推送 `v*` Tag 时自动构建 Windows amd64 版本，并发布到 GitHub Releases。

1. 将需要发布的代码提交到仓库。
2. 在对应提交上创建版本 Tag，并推送到 GitHub。

```powershell
git tag -a v0.1.1 -m "ETSDB Studio v0.1.1"
git push origin master
git push origin v0.1.1
```

工作流安装依赖、执行 Go 测试与静态检查，然后运行包含前端类型检查的桌面构建。所有步骤成功后，Release 会附带以下文件。

| 附件 | 内容 |
| --- | --- |
| `etsdb-studio-setup-0.1.1-amd64.exe` | Windows 安装包 |
| `etsdb-studio-0.1.1-windows-amd64.zip` | 含应用程序与图标的便携版，解压后运行 |
| `SHA256SUMS.txt` | 安装包与便携版的 SHA-256 校验值 |

正式版 Tag 使用 `v0.1.1` 格式。预发布版可使用 `v0.2.0-rc1` 或 `v0.1.1-beta.1`，对应 Release 会标记为预发布。

工作流从 Tag 自动设置构建版本，并以构建当天的 UTC 日期设置发布日期。界面“关于”、Windows 版本信息和安装包文件名均使用该构建版本。修改只发生在 CI 工作目录中。本地开发和本地打包使用仓库中的 `src/app-info.ts`。

在 GitHub 的 Actions 页面查看构建进度。上传中途失败时，Release 会保留为草稿，可以重跑失败的工作流。已发布的版本需要通过新版本号和新 Tag 继续发布。

修复工作流后，应在包含修复的提交上创建新 Tag，例如 `v0.2.0-rc2`。重跑旧 Tag 的任务仍使用该 Tag 对应的工作流和源码。

仓库需要启用 GitHub Actions，并允许工作流使用 `contents: write` 权限。发布使用 GitHub 自动提供的 `GITHUB_TOKEN`。
