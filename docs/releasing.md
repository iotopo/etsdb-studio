# 发布指南

仓库通过 `.github/workflows/release.yml` 在推送 `v*` Tag 时自动构建 Windows amd64 版本，并发布到 GitHub Releases。

1. 修改 `src/app-info.ts` 中的 `version` 和 `releaseDate`，例如版本 `0.1.1` 和本次发布的日期。
2. 提交版本变更，创建与应用版本一致的 Tag，并推送到 GitHub。

```powershell
git add src/app-info.ts
git commit -m "chore: 发布 v0.1.1"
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

正式版 Tag 使用 `v0.1.1` 格式。预发布版可使用 `v0.1.1-beta.1`，同时将应用版本设为 `0.1.1-beta.1`，对应 Release 会标记为预发布。Tag 与应用版本不一致时，工作流会报错。

在 GitHub 的 Actions 页面查看构建进度。上传中途失败时，Release 会保留为草稿，可以重跑失败的工作流。已发布的版本需要通过新版本号和新 Tag 继续发布。

仓库需要启用 GitHub Actions，并允许工作流使用 `contents: write` 权限。发布使用 GitHub 自动提供的 `GITHUB_TOKEN`。
