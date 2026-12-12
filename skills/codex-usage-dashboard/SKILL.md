---
name: codex-usage-dashboard
description: Open the local Codex Usage Dashboard for per-conversation usage and imported device snapshots.
---

Resolve paths relative to this SKILL.md, regardless of the user's project directory.

1. Run `node scripts/install_runtime.mjs --ensure` in this skill directory.
   It verifies the native executable against the manifest and version.
   Installation needs Node 18+ and a matching release or local manifest.
   If verification fails, report the error and the source build instructions
   in the repository README. Do not launch an unverified executable.
2. Run the verified path with `--open --port 0` in a persistent process.
   Use `--serve --port 0` for a headless launch. The process serves the
   dashboard until it is stopped. If this conversation already started a
   matching dashboard, verify its build ID and log sources before reuse.
3. Return the loopback URL printed by the running executable. Check
   `/api/health` against `--build-info`. Stop only a process started for this
   user when explicitly asked. Leave unrelated services running.

For a requested snapshot, use `--export-snapshot PATH` with a new .json.gz
file and add `--redact` for a sharing export. Keep paths with spaces in one
argument. Opening the native executable without flags starts the desktop app.
