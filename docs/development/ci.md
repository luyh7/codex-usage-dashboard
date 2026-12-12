# 持续集成与发布

[客户端工作流](../../.github/workflows/native.yml)根据[变更判断脚本](../../tools/ci-changes.mjs)决定是否调用[构建工作流](../../.github/workflows/validate.yml)。纯文档修改跳过构建，不会取消正在运行的代码检查。手动触发、版本标签或无法确定变更范围时执行完整检查。

## 检查分工

1. Node.js 24 运行 `npm run validate`，核对 Go 程序、技能、安装器和版本说明，并测试变更判断与制品合并。
2. Linux x64、Windows x64、macOS Intel 和 Apple Silicon 分别用 `go.mod` 指定的工具链构建。各平台运行 Go 测试、静态检查和 HTTP 边界测试。Linux 额外检查格式、依赖、WebAssembly 和并发竞争，并在 Chromium 中验证安装后的悬浮提示、搜索和窄屏布局。Windows 核对可执行文件依赖。
3. 各平台用同一份本机程序生成命令行文件和[桌面安装包](../desktop.md)。校验安装、启动、构建编号、模拟用量、浏览器资源和损坏文件拦截。安装器测试使用独立临时目录。
4. 汇总步骤拒绝缺失或重复的平台、错误版本、文件名或 SHA-256 不一致的制品。最终候选包含四份命令行程序、四份桌面包、`manifest.json` 和 `SHA256SUMS`。

## 发布条件

只有推送稳定版 `vX.Y.Z` 标签才会进入正式发布。版本须匹配，提交须在 `origin/main` 的历史中，GitHub 上须已有相应的草稿版本。流程重新核对校验值后上传候选并公开草稿。四个平台随后用 `node tools/verify_native.mjs --published` 从发布地址验证下载和安装。开发版本和普通构建不会发布。

本地验证命令见[开发指南](README.md#packaging-and-checks)。交叉编译用于检查目标架构，实际安装和启动仍需对应的操作系统。
