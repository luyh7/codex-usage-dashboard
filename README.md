<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme/cud-soft-readme-dark.svg">
    <img src="assets/readme/cud-soft-readme-light.svg" alt="Codex Usage Dashboard" width="800">
  </picture>
</p>

<p align="center">
  <strong>See where your Codex tokens go.</strong><br>
  Local session analytics for OpenAI Codex — tokens, estimated costs, and agent activity.
</p>

<p align="center">
  <a href="https://github.com/luyh7/codex-usage-dashboard/releases/latest"><img src="https://img.shields.io/github/v/release/luyh7/codex-usage-dashboard?style=flat-square&amp;labelColor=07594d&amp;color=00a469" alt="Latest release"></a>
  <a href="https://github.com/luyh7/codex-usage-dashboard/actions/workflows/native.yml"><img src="https://img.shields.io/github/actions/workflow/status/luyh7/codex-usage-dashboard/native.yml?branch=main&amp;style=flat-square&amp;label=build&amp;labelColor=07594d&amp;color=00a469" alt="Native build status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-00a469?style=flat-square&amp;labelColor=07594d" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#features">Features</a> ·
  <a href="docs/usage.md">Usage guide</a> ·
  <a href="https://github.com/luyh7/codex-usage-dashboard/releases">Releases</a> ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="assets/readme/overview.png" alt="Dashboard with project groups, main threads and subagents, usage metrics, and session details. Demo data shown." width="1600">
</p>

<p align="center"><strong>How many tokens did you burn through in Codex this week? 🌙</strong></p>

<p align="center">
  <img src="assets/readme/share.png" alt="Pixel-art night sky card with demo data from the last 7 days showing 12.84M tokens, $21.21 in estimated costs, 10 sessions, and an 89.5% cache hit rate." width="520">
</p>

<p align="center"><sub>The dashboard and share card both use demo data.</sub></p>

## Quick start

Download the [desktop installer or CLI](https://github.com/luyh7/codex-usage-dashboard/releases/latest). Use **Settings → Desktop → Check for updates** on 1.1.1–1.1.5 or the reissued 2.0 client. For 1.0.1, 1.1.0 and the first 2.0.0 build, install the new package once.

### Build the Go client from source

Run these commands from the repository root with Go 1.27.3. The native window and web app share the same MyGo UI.

```bash
go run ./tools/gobuild
./dist/codex-usage-dashboard
```

On Windows run `dist\codex-usage-dashboard.exe`. For the browser, use `./dist/codex-usage-dashboard --serve --port 0` and open the printed loopback URL. Set `COUSASH_CONFIG_DIR` to a separate directory to try it with isolated settings and snapshots.

[Development](docs/development/README.md) · [Migration benchmarks](benchmarks/mygo/README.md)

### Install this build as a Codex skill

To install it locally after building, use Node.js 18 or later and the matching offline manifest.

```bash
node tools/package_release.mjs --skip-build
node bin/install.js --offline --runtime-manifest dist/release/manifest.json
```

See the [usage guide](docs/usage.md) for the installation path, [desktop guide](docs/desktop.md) for packaging and [Releases](https://github.com/luyh7/codex-usage-dashboard/releases) for published versions.

## Features

| Explore | What you can do |
| --- | --- |
| **Find the sessions that matter** | Browse by project or session. Search, filter by date, environment, model, or status, and sort to find the work you want to inspect. |
| **Follow main threads and subagents** | Expand a session group to see each agent's usage. Inherited parent history is removed from child totals to avoid double counting. |
| **Understand token spend** | Inspect input, cached input, and output usage, including reasoning within output. See estimated costs, models, reasoning effort, and tool calls. |
| **See patterns over time** | Daily token usage, cumulative cost trends, cache hit rate, model breakdowns, and a timeline for each session. |
| **Bring devices together** | Specify accessible Windows and WSL paths with repeated `--codex-home` flags or import snapshots from another device. |
| **Read it your way** | English and Chinese, flexible date ranges, and a saved display timezone. |

### Share your usage

Select **Share** in the top right to save the filtered totals as a PNG or copy the image. Turn off **Show cost** to show output tokens instead. The card is generated locally and includes only the time period and totals.

## Local by design

Your Codex logs stay on your machine. The dashboard reads them without modifying them, requires no API key, and defaults to `127.0.0.1`.

The Go executable embeds the browser interface. It reads active and archived Codex logs, including compressed `.jsonl.zst` histories, and updates the dashboard as local usage changes.

## Across devices

1. On the source device, open **Settings → Device data** and choose **Export this device**.
2. **Transfer** the `.json.gz` file to the receiving device.
3. Open **Settings → Device data** on the receiving device and choose **Import snapshot**.

Re-importing a newer snapshot updates that device's data. Imported snapshots live outside the skill directory, so reinstalling the skill preserves them. This is a manual workflow; see the [snapshot guide](docs/usage.md#multi-device-snapshots) for details.

## Understanding the numbers

The total usage card and usage tooltips show estimated output speed in `tok/s`. A session's event table shows speed for individual requests with usable timing data. Aggregates divide output tokens by the total measured duration. Missing or buffered timestamps can limit coverage and accuracy. See [the usage guide](docs/usage.md#token-and-agent-accounting).

- **Costs are estimates.** They use public API pricing and the model, context, and service tier recorded in the logs. They are not your ChatGPT/Codex subscription bill or remaining quota.
- **Reasoning is part of output.** It is shown as a breakdown, not charged a second time.
- **Coverage follows saved logs.** Temporary `ephemeral` side chats are not included because they do not persist the session logs this dashboard reads.

See [data and pricing](docs/usage.md#data-and-pricing) for historical rates, unknown pricing, and accounting details.

## Documentation

- [Usage guide](docs/usage.md) — installation, launch options, data sources, snapshots, and troubleshooting.
- [Development](docs/development/README.md) — build from source, checks, and release packaging.
- [Release notes](https://github.com/luyh7/codex-usage-dashboard/releases) — what's changed.

## Contributing

[Bug reports and feature requests](https://github.com/luyh7/codex-usage-dashboard/issues) are welcome. Include your OS, dashboard version, and steps to reproduce. To work on the project, start with the [development guide](docs/development/README.md).

## License

[MIT](LICENSE).
