# Development

[← README](../../README.md) · [Usage guide](../usage.md)

See [desktop builds and distribution](../desktop.md) for installation and platform details.

[CI routing, caches and platform checks](ci.md) describes the shared validation pipeline and documentation-only pushes.

## Go and MyGo development

Use Go 1.27.3 from the repository root. The build compiles the shared UI for `js/wasm`, compresses it, copies the matching Go runtime loader, and embeds those assets in a standalone native executable. Windows links the same build twice, as a GUI executable for the installer and a `-cli.exe` console executable for terminals and the skill. The first build needs access to the Go module proxy. The web loader contains no dashboard logic.

```bash
go run ./tools/gobuild
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go vet ./...
GOOS=js GOARCH=wasm CGO_ENABLED=0 go vet ./cmd/browser ./internal/frontend
go test -race ./internal/engine ./internal/frontend
```

On macOS run `go run ./tools/macosbundle` after the build to wrap the executable in a local ad hoc signed app. Use `-o` with a new destination for a second bundle. This is only for local development. On Windows use `$env:CGO_ENABLED = '0'` in PowerShell for the standard tests. The race detector needs cgo.

The following commands start the desktop and HTTP modes respectively. Use an isolated state path for development. Each server prints its own address. Compare `--build-info` with `/api/health` when checking a build.

```bash
export COUSASH_CONFIG_DIR="$PWD/output/dev/state"
mkdir -p output/dev/home/sessions
go run ./tools/gobuild -run -- --codex-home "$PWD/output/dev/home"
go run ./tools/gobuild -run -- --serve --port 0 --codex-home "$PWD/output/dev/home"
```

Omitting `--codex-home` uses the configured sources, `CODEX_HOME` or `~/.codex`. The program reads active, archived and compressed rollouts. Its rebuildable local index lives under `go-index-v2` in the state directory. Imported snapshots and preferences use the 1.x state layout. Avoid concurrent configuration writes from multiple application versions. Full exports may contain local paths and prompts.

| Path | Responsibility |
| --- | --- |
| `main.go` | Startup, tray, local server and embedded assets |
| `internal/engine` | Parsing, pricing, immutable indexes, query cache and HTTP API |
| `internal/model` | Data shared by both builds |
| `internal/frontend` | MyGo components, native HTTP, browser Fetch and initial HTML |
| `internal/assets` | Embedded brand artwork, font subsets and licenses |
| `assets/icons` | Tray and platform icons |
| `webassets` | HTML template, boot script and generated browser artifacts |
| `cmd/browser` | WebAssembly entry point |
| `tools/gobuild` | Reproducible release build and build identity |
| `internal/engine/prices-v1.json` | Shared historical prices |

Use `go run ./tools/gobuild -os windows -arch amd64 -o dist/dashboard` to cross-compile. The executable supports `--once --json` and `--export-snapshot export.json.gz`. Pass `--redact` for a reduced sharing export. Use a new output file each time. See the [measurement report](../../benchmarks/mygo/README.md) for migration limits.

The browser defaults to MyGo's software rasterizer on a 2D canvas. Use `?renderer=webgl` to try the WebGL path on a different GPU. The switch is scoped to the app's first canvas. Recheck both paths when updating MyGo. The desktop renderer is unchanged.

The native and web clients share the [Clear Mint](../design/clear-mint/README.md) layout, icons and interactions. The browser shows a read-only HTML preview while the canvas loads. Use the [UI contract](ui-contract.md) to check the rendered controls, keyboard navigation and tooltip placement. Use the shared MyGo controls for popups.

The shared inspector requests `/api/v2/session?timeline=compact` with the selected ID and revision. The parallel arrays `times`, `event_models`, `deltas` and `totals` are in chronological order. The `costs` array contains uncached input, cached input, separately billed cache writes and output in USD. The usage records section reads ten events per request from `/api/v2/events`. More information requests `timeline=info` for the prompt, response preview, tool counts, pricing groups and CLI metadata. Session titles can contain excerpts of prompts. `timeline=true` continues to return complete event records. If the v2 local index or its delta is missing or fails checksum verification, the engine uses the source logs to recover. Back up imported snapshots and preferences separately.

See the [second performance comparison](../../benchmarks/mygo/round2/README.md) for browser, service, desktop and build measurements.

## Packaging and checks

Node.js is used by the skill installer, release scripts and integration tests. CI uses Node 24. These scripts use built-in modules and do not require an npm dependency install. The dashboard build and runtime need no Node.js installation.

```bash
npm run validate
node --test tools/security.test.mjs
node tools/package_release.mjs --skip-build --desktop
node tools/verify_native.mjs
```

Run the Go build first. Omit `--desktop` for a CLI-only local manifest. Desktop packaging requires native tools on each host, as described in [CI](ci.md). The verifier installs into a temporary Codex home, runs the installed executable without interpreters on PATH, checks the WebAssembly, requests a fixture total, repeats installation and rejects a corrupt candidate. Set `PLAYWRIGHT_MODULE` to the absolute path of Playwright's `index.mjs` and `CHROMIUM_PATH` to a Chromium executable for an additional browser check. Linux CI runs this check using a temporary Playwright installation. Compatibility samples are in `internal/engine/testdata`.

## Design and screenshots

Use the [Clear Mint references](../design/README.md) and [UI contract](ui-contract.md). Use synthetic data for screenshots. To run Chromium against isolated sample data, see the [benchmark instructions](../../benchmarks/mygo/cleanup/README.md) and set `SAVE_SCREENSHOTS=1`. The local benchmark writes images under `output/verification`.

The Go build embeds checked-in fonts. To refresh the subsets after adding glyphs, supply the three original Clear Mint WOFF2 faces to `python3 tools/subset_dashboard_fonts.py DIRECTORY` with `fonttools[woff]` installed. The source faces can be extracted from the Git history with `git archive a7f422d web/src/assets/fonts | tar -x -C output` after creating `output`. Pass `output/web/src/assets/fonts` to the script. Keep the licenses with the subsets.
