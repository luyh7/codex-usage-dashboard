<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme/cud-soft-readme-dark.svg">
    <img src="assets/readme/cud-soft-readme-light.svg" alt="Codex Usage Dashboard" width="800">
  </picture>
</p>

<p align="center">
  <strong>看清每个 Codex 会话的消耗。</strong><br>
  在本地查看 Token、估算费用，以及主会话和子代理的用量。
</p>

<p align="center">
  <a href="https://github.com/luyh7/codex-usage-dashboard/releases/latest"><img src="https://img.shields.io/github/v/release/luyh7/codex-usage-dashboard?style=flat-square&amp;labelColor=07594d&amp;color=00a469" alt="最新版本"></a>
  <a href="https://github.com/luyh7/codex-usage-dashboard/actions/workflows/native.yml"><img src="https://img.shields.io/github/actions/workflow/status/luyh7/codex-usage-dashboard/native.yml?branch=main&amp;style=flat-square&amp;label=build&amp;labelColor=07594d&amp;color=00a469" alt="原生构建状态"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-00a469?style=flat-square&amp;labelColor=07594d" alt="MIT 许可证"></a>
</p>

<p align="center">
  <a href="#快速开始">快速开始</a> ·
  <a href="#功能">功能</a> ·
  <a href="docs/usage.md">使用指南</a> ·
  <a href="https://github.com/luyh7/codex-usage-dashboard/releases">版本更新</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <img src="assets/readme/overview-zh.png" alt="界面示例：按项目分组、展开的主会话与子代理、用量统计和会话详情。截图使用演示数据。" width="1600">
</p>

<p align="center"><strong>你的 Codex 这一周烧了多少 Token？🌙</strong></p>

<p align="center">
  <img src="assets/readme/share-zh.png" alt="像素夜景分享图，示例数据为近 7 天使用 12.84M Token，估算费用 21.21 美元，共 10 个会话，缓存命中率 89.5%。" width="520">
</p>

<p align="center"><sub>主页和分享图均使用演示数据。</sub></p>

## 快速开始

可直接下载[桌面安装包或命令行程序](https://github.com/luyh7/codex-usage-dashboard/releases/latest)。1.1.1～1.1.5 和重发的 2.0.0 可在「设置 → 客户端 → 检查更新」中升级。1.0.1、1.1.0 和首批 2.0.0 用户请手动安装一次。

### 从当前源码运行 Go 版

安装 Go 1.27.3 后，在仓库根目录执行以下命令。桌面版和网页版共用 MyGo 界面，构建只需要 Go。

```bash
go run ./tools/gobuild
./dist/codex-usage-dashboard
```

在 Windows 上运行 `dist\codex-usage-dashboard.exe`。若想在浏览器里查看，运行 `./dist/codex-usage-dashboard --serve --port 0`，打开终端打印的本机地址。试用时可将 `COUSASH_CONFIG_DIR` 指向独立目录。

[开发与验证](docs/development/README.md) · [实测性能与迁移范围](benchmarks/mygo/README.md)

### 将本次构建安装为 Codex 技能

构建完成后，可用 Node.js 18 或更高版本从本地安装。

```bash
node tools/package_release.mjs --skip-build
node bin/install.js --offline --runtime-manifest dist/release/manifest.json
```

安装位置见[使用指南](docs/usage.md)，桌面安装包见[桌面说明](docs/desktop.md)，已发布版本见[版本记录](https://github.com/luyh7/codex-usage-dashboard/releases)。

## 功能

| 功能 | 你可以做什么 |
| --- | --- |
| **找到值得关注的会话** | 按项目或会话浏览，结合搜索、日期范围、环境、模型、状态筛选及排序，定位需要查看的工作。 |
| **追踪主会话与子代理** | 展开会话组，查看每个 Agent 的消耗。子代理继承的父会话历史会被扣除，避免重复统计。 |
| **看懂 Token 花在哪里** | 查看输入、缓存输入、输出及其中推理部分的用量，同时了解估算费用、模型、推理强度和工具调用。 |
| **观察用量变化** | 每日 Token 用量、累计费用走势、缓存命中率、模型构成，以及单个会话的用量时间线。 |
| **汇总不同设备的数据** | 可多次使用 `--codex-home` 指定能访问的 Windows 和 WSL 目录，也可手动导入其他设备的快照。 |
| **按自己的习惯查看** | 支持中英文、灵活的日期范围和持久化的显示时区设置。 |

### 分享用量

点击主页右上角的「分享」，把当前筛选结果保存为 PNG，或直接复制图片。取消勾选「显示费用」后，图片会改为显示输出 Token 数。图片在本机生成，只包含时段和汇总数据。

## 数据留在本地

面板只读取 Codex 日志，不修改原始日志，也不自动上传日志。无需 API Key，默认通过 `127.0.0.1` 提供服务。

Go 程序内嵌 MyGo 网页版，可读取活跃和已归档的 Codex 日志，包括压缩的 `.jsonl.zst` 历史记录，并随本地用量变化更新面板。

## 多设备使用

1. 在来源设备打开**设置 → 设备数据**，选择**导出本机快照**。
2. 将 `.json.gz` 文件**传到接收设备**。
3. 在接收设备打开**设置 → 设备数据**，选择**导入快照**。

再次导入同一设备的新快照会更新其数据。已导入快照保存在技能目录之外，重新安装技能也会保留。这是手动导出、导入流程，详见[快照指南](docs/usage.md#multi-device-snapshots)。

## 如何理解这些数字

总用量卡片和用量悬浮提示显示估算输出速度（`tok/s`）。面板用有有效计时的输出量除以对应总时长，缺失或延迟写入的时间戳会影响结果。

- **费用是估算值。** 根据公开 API 单价及日志记录的模型、上下文和服务档位计算，不代表 ChatGPT/Codex 订阅账单或剩余额度。
- **推理用量属于输出。** 作为输出中的细分展示，不会再次计费。
- **统计范围取决于已保存的日志。** 临时的 `ephemeral` side chat 不保存本面板读取的会话日志，因此不在统计范围内。

历史价格、未知定价和统计口径见[数据与计价说明](docs/usage.md#data-and-pricing)。

## 文档

- [使用指南](docs/usage.md) — 安装、启动参数、数据来源、快照与常见问题（英文）。
- [开发指南](docs/development/README.md) — 源码构建、检查和发布打包（英文）。
- [版本记录](https://github.com/luyh7/codex-usage-dashboard/releases) — 每个版本的变化。

## 参与贡献

欢迎提交 [Bug 和功能建议](https://github.com/luyh7/codex-usage-dashboard/issues)。反馈问题时请附上操作系统、面板版本和复现步骤。参与开发请先阅读[开发指南](docs/development/README.md)。

## 许可证

[MIT](LICENSE)。
