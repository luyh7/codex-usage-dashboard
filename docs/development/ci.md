# 持续集成与发布

[客户端工作流](../../.github/workflows/native.yml)根据[变更判断脚本](../../tools/ci-changes.mjs)决定是否调用[构建工作流](../../.github/workflows/validate.yml)。纯文档修改跳过构建，不会取消正在运行的代码检查。手动触发、版本标签或无法确定变更范围时执行完整检查。

## 检查分工

1. Node.js 24 运行 `npm run validate`，核对 Go 程序、技能、安装器和版本说明，并测试变更判断与制品合并。
2. Linux x64、Windows x64、macOS Intel 和 Apple Silicon 分别用 `go.mod` 指定的工具链构建。各平台运行 Go 测试、静态检查和 HTTP 边界测试。Linux 额外检查格式、依赖、WebAssembly 和并发竞争，并在 Chromium 中验证安装后的悬浮提示、搜索和窄屏布局。Windows 核对可执行文件依赖。
3. 各平台用同一份本机程序生成命令行文件和[桌面安装包](../desktop.md)。校验安装、启动、构建编号、模拟用量、浏览器资源和损坏文件拦截。安装器测试使用独立临时目录。
4. 汇总步骤拒绝缺失或重复的平台、错误版本、文件名或 SHA-256 不一致的制品。最终候选包含四份命令行程序、四份桌面包、两份 Mac 更新归档、`manifest.json` 和 `SHA256SUMS`。

## 签名与发布

1. 将稳定版本提交到 `main`。从该提交通过验证的工作流下载 `release-candidate`，在空目录中运行 `shasum -a 256 -c SHA256SUMS`。核对 `manifest.json` 的 `commit` 与目标提交。
2. 在持有长期密钥的 Mac 上执行 `GITHUB_SHA=$(git rev-parse HEAD) go run ./tools/signupdates <候选目录>`。工具使用用户配置目录 `~/.config/codex-usage-dashboard-release` 中的原始签名密钥与密码文件，为四个更新包添加带文件名和版本的签名，生成 `latest.json` 并更新校验值。禁止把签名材料放到仓库、候选目录或 CI。
3. 使用 `go run ./tools/signupdates -verify <候选目录>` 检查签名，再把全部文件上传至对应的 GitHub 草稿。不要在签名后单独重建任何文件。
4. 推送与目标提交匹配的 `vX.Y.Z` 标签。标签工作流检查主线历史、版本、候选提交、校验和与四个平台的签名，随后公开草稿。对已获授权的同版本重发，先备份原文件并替换为已签名文件，更新标签时使用精确的旧标签对象作为租约。工作流对已公开版本只做验证。各平台随后从公开地址下载并验证安装。
