# Usage guide

[README](../README.md) · [Desktop](desktop.md) · [Development](development/README.md)

## Install and launch

Download the [Go / MyGo release](https://github.com/luyh7/codex-usage-dashboard/releases/latest) or build it from source. Run `go run ./tools/gobuild` from the repository root with the Go version in `go.mod`. The executable in `dist` includes the desktop app, HTTP server and browser UI. It can run without Go or Node.js installed.

```bash
./dist/codex-usage-dashboard
./dist/codex-usage-dashboard --serve --port 0
```

Choose one command. The first opens the native window. The second prints the local URL and serves until Ctrl+C. Use `dist\codex-usage-dashboard.exe` on Windows. Desktop-only settings such as start at login appear in the native window.

To install this checkout as a skill, build first, then run these commands with Node.js 18 or later.

```bash
node tools/package_release.mjs --skip-build
node bin/install.js --offline --runtime-manifest dist/release/manifest.json
```

The skill goes into `~/.agents/skills/codex-usage-dashboard`, or `$CODEX_HOME/skills/codex-usage-dashboard` when set. Invoke `$codex-usage-dashboard` or run the executable in its `runtime` directory. The installer accepts `--open` for the native window and `--shortcut` for a Windows desktop shortcut. It preserves predecessor skill directories. Use a trusted local manifest matching the skill version. Published builds are listed on [Releases](https://github.com/luyh7/codex-usage-dashboard/releases).

## Command line

| Flag | Effect |
| --- | --- |
| `--open` or `--launch` | Open the browser and run the HTTP server in the foreground |
| `--serve` or `--no-browser` | Run the server without opening a window |
| `--port 0` | Choose an available port, the default |
| `--host 127.0.0.1` | Bind to a loopback address |
| `--codex-home PATH` | Specify a Codex home. Repeat to include multiple roots |
| `--timezone Asia/Shanghai` | Override the display timezone |
| `--once` or `--once --json` | Print one reading and exit |
| `--export-snapshot PATH` | Write a new local snapshot. Use a `.gz` suffix for gzip |
| `--redact` | Reduce identifying information in the requested snapshot |
| `--build-info` | Print the version, UI, implementation and build ID |

The server checks Host, Origin and browser request context. For writes, the client fetches a per-process token from `/api/security/token` and sends `X-Codex-Write-Token`. Keep this service local. To stop it, quit the native app or stop the foreground command.

## Reading the dashboard

The overview defaults to **By project**. Switch to **By session** for a flat list, or expand project groups to inspect a main thread and its subagents.

Open the date picker and choose **Day**, **Month**, or **Year**. Choose one month or year and press **Apply** for that period alone. To select a range, click the first and last periods in either order, even across pages. Hover over a second period or move with the arrow keys to preview the range and its total. Click either date at the bottom to adjust that end. **Full year** selects the year shown in the month view. The current month and year end today in your display timezone. The date button and share card show whole months and years by name, including periods that run through today. Open the picker to see the exact dates.

The bars compare token usage with the largest total on the page. Hover or focus a month or year to see the exact count. Only **Apply** updates the dashboard.

The top metrics follow the selected date range and filters across all result pages. Select a session to see its own usage, cost breakdown, timeline, and further metadata. A session group's total includes its main thread and subagents. The selected main-thread detail shows only that thread's own usage.

Select **Share** to capture the current overview totals on a pixel-art night sky card. A range from the first of a previous month through today shows both months, with the year shown once if they fall in the same year. A range from January 1 through today shows only the year or years. Past weeks show their start and end dates. Date ranges show a shared year or month only once. **This week** and **Last 7 days** keep their short labels. **All** shows the year or range of years covered by the filtered usage records. Turn off **Show cost** to hide the USD estimate. The preview stays fixed until you close it. **Save image** exports a PNG, and **Copy image** puts it on the clipboard where supported. Cards are generated locally and omit search terms, project names, paths, and session content.

Preferences include English/Chinese and a saved display timezone.

## Data sources

The dashboard reads active and archived logs from each configured Codex home:

```text
~/.codex/sessions
~/.codex/archived_sessions
```

Both `.jsonl` and Codex's compressed `.jsonl.zst` histories are supported. Log compression and resumption do not cause both representations to be counted as separate usage.

The default source is `$CODEX_HOME` or `~/.codex`. In **Settings → Codex log sources**, add a folder using the native picker or enter a full path in the browser. Explicit `--codex-home` flags override saved sources at launch. Provide Windows and WSL paths explicitly when both are accessible. Accessing a network path can start the corresponding distribution.

```bash
./dist/codex-usage-dashboard --serve --port 0 \
  --codex-home "$HOME/.codex" \
  --codex-home "/mnt/c/Users/YOUR_WINDOWS_USERNAME/.codex"
```

The program reads local files without modifying the original logs. It requires no API key.

## Data and pricing

The dollar amounts estimate API-equivalent usage in the logs. Subscription billing and remaining quota are separate. The bundled [price table](../internal/engine/prices-v1.json) defines models, aliases, effective dates, context boundaries and service tiers. The [pricing code](../internal/engine/pricing.go) applies these rules locally. Each build uses the rates shipped with it.

### Token and agent accounting

- **Cached input is part of input.** Uncached and cached input are priced using their respective rates.
- **Reasoning is part of output.** Its usage is shown as a detail within output and is not billed a second time.
- **Forked history is removed from child usage.** Parent history inherited by a subagent is excluded from the child's totals, costs, and timeline.
- **Service-tier changes apply to the corresponding events.** When a subagent log omits the tier, it inherits the parent's tier at spawn until it records a tier change of its own.
- **Unknown pricing stays unknown or partially known.** The dashboard displays `codex-auto-review` as $0.00 by project convention.

Estimated output speed uses output tokens divided by the total measured duration of requests with usable timestamps. The engine excludes duplicate usage and attempts to exclude tool and user waits. Buffered events or missing timestamps limit accuracy. A dash indicates insufficient timing data.

### Coverage

This dashboard is designed for OpenAI Codex Desktop/CLI local session logs. It does not collect usage from Claude Code, Cursor, or generic OpenAI API applications.

Temporary Codex side chats with `ephemeral: true` do not persist the session logs this dashboard reads. They can consume model usage without appearing in its totals.

## Multi-device snapshots

### Export

In **Settings → Device data**, choose a full export for your own devices. The filename includes the hostname and device code, for example `cud-work-laptop-mac-9f3a72c1.json.gz`. The native save dialog starts in Documents when available and remembers the last successful export directory. Browser downloads follow browser settings. Full files can contain paths and prompts.

Use a redacted export for sharing. The default name is `cud-shared.json.gz`. It retains statistical timing, usage, costs, model names and pseudonymous relationships. Review the file before sharing. Keep `export-redaction.key` private. The key preserves anonymous identifiers across exports. Use only one export mode per source in a combined dashboard because full and redacted files have different device identities.

```bash
./dist/codex-usage-dashboard --export-snapshot local.json.gz
./dist/codex-usage-dashboard --export-snapshot shared.json.gz --redact
```

Use a new path for each file. A `.json` destination writes uncompressed JSON. HTTP clients can use `/api/export.json` or `/api/export.json.gz` and append `?mode=redacted` for sharing.

### Import and manage

Transfer the file manually and choose **Import snapshot** on the receiving device. The server accepts version 1 JSON and gzipped JSON with a 512 MiB decompressed size limit. Reimporting merges sessions for the device by ID. Use the newest snapshot. Renaming the device changes its local label. Removing an import leaves the source logs intact.

## State and troubleshooting

The state directory is `cousash` under the OS user configuration directory. Set `COUSASH_CONFIG_DIR` to an independent directory for testing. Keep `preferences.json`, `remotes`, the redaction key, device seed if present and desktop preferences when making a backup. The `go-index-v2` cache is rebuildable from local logs. Keep the whole state directory private.

- **No sessions**. Check the active date and model filters, source directory and file permissions. Inspect `/api/health` for the index phase and active roots.
- **Wrong instance**. Use the printed address. Compare `/api/health` with `--build-info` for the same executable.
- **No interactive canvas**. Rebuild with `go run ./tools/gobuild`, restart the process and verify the browser can load `/app.wasm`. Test without browser extensions that block WebAssembly.
- **Installation mismatch**. Build and package the same checkout. Leave existing files and other processes in place if verification fails.
