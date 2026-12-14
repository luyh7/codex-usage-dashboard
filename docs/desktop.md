# 桌面版

[首页](../README.zh-CN.md) · [使用指南](usage.md) · [开发与验证](development/README.md)

Go 2.0 版的桌面、命令行和浏览器界面来自同一份程序。正式发布的安装包和历史版本见 [Releases](https://github.com/luyh7/codex-usage-dashboard/releases)。

## 本地运行与打包

在仓库根目录使用 `go.mod` 指定的 Go 版本运行 `go run ./tools/gobuild`。Windows 下双击 `dist/codex-usage-dashboard.exe` 打开桌面版，在终端中使用 `dist/codex-usage-dashboard-cli.exe`。在 macOS 上还可以用 `go run ./tools/macosbundle` 创建本地应用。默认输出路径已存在时，用 `-o` 另选新路径。

在目标系统构建后运行 `node tools/package_release.mjs --skip-build --desktop`，再用 `node tools/verify_native.mjs` 核对安装文件和运行结果。输出位于 `dist/release`。

| 平台 | 本机打包工具 | 产物 |
| --- | --- | --- |
| macOS Apple Silicon 与 Intel | codesign、hdiutil | DMG，应用使用本地临时签名，未公证 |
| Windows x64 | NSIS | 当前用户安装程序和开始菜单快捷方式 |
| Linux x64 | dpkg-deb | Debian 包和桌面入口 |

仅安装来源可信且校验值一致的文件。若系统提示签名或信誉问题，参阅 [macOS 安装说明](https://support.apple.com/guide/mac-help/mh40616/mac)或 [Windows 安装说明](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation)。

## 窗口与设置

启动时程序会选择一个空闲的本机端口。在桌面窗口的设置中可以看到客户端选项。Windows 成功创建托盘后，可将关闭窗口设为保留在托盘。其他平台沿用系统默认行为。设置 `COUSASH_CONFIG_DIR` 启动独立测试实例时，登录启动选项会禁用。网页版使用浏览器管理下载，只显示适用的设置。

## 更新与回退

Windows x64 和 Apple Silicon Mac 的 1.1.1～1.1.5 可在「设置 → 客户端 → 检查更新」中升级。Windows 安装向导沿用原安装目录，覆盖更新并保留配置。如果同时装过 1.x 和带 MyGo 后缀的 2.0，安装完成后只保留一个 Codex Usage Dashboard 入口。Mac 会替换原应用。1.0.1、1.1.0 和首批 2.0.0 需要手动换装一次。如果检查更新只提示查看发布页，说明仍在使用首批 2.0.0。

在「设置 → 客户端」点击「检查更新」。发现新版本时，弹窗会列出当前版本、可用版本和更新内容。选择「稍后再说」可关闭弹窗，下次检查时仍可更新。点击「下载并安装」后，弹窗会显示下载进度。使用重发版 2.0.0、2.0.1 或 2.0.2 时，「下载并安装」按钮直接出现在设置页。

应用会检查签名、文件名和版本。Windows 和 macOS 安装后重新启动，macOS 需要从可写位置的 .app 启动。Linux 使用 pkexec 调用 dpkg，需要系统授权，安装后请重新启动应用。检查失败时可以重试或从发布页下载。

手动安装或回退前请先退出应用并备份配置目录，保留偏好、导入的快照、设备信息和脱敏密钥。默认配置保存在系统用户配置目录下的 `cousash`。回退时安装对应版本的应用，并使用匹配的技能安装包。避免多个版本同时写入同一配置目录。
