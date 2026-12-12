#!/usr/bin/env node
// Installation only. The installed executable handles every normal launch.
import { createHash, randomBytes } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { readFile, writeFile, mkdir, rename, chmod, rm, realpath } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const skillRoot = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
export const platformKey = () =>
  `${process.platform === 'win32' ? 'windows' : process.platform}-${process.arch}`;
export const binaryName = () => `codex-usage-dashboard${process.platform === 'win32' ? '.exe' : ''}`;
const hash = (data) => createHash('sha256').update(data).digest('hex');
async function readOptional(file) {
  try {
    return await readFile(file);
  } catch (e) {
    if (e.code !== 'ENOENT') throw e;
  }
}
async function atomic(file, bytes, mode = 0o600) {
  const temp = file + '.' + randomBytes(8).toString('hex') + '.tmp';
  try {
    await writeFile(temp, bytes, { mode });
    await rename(temp, file);
  } finally {
    await rm(temp, { force: true });
  }
}
async function download(url, limit) {
  if (!url.startsWith('https://')) throw Error('Native downloads require HTTPS');
  const response = await fetch(url, { signal: AbortSignal.timeout(60000) });
  if (!response.ok) throw Error(`Download failed (${response.status}): ${url}`);
  if (!response.url.startsWith('https://')) throw Error('Insecure download redirect');
  const chunks = [];
  let total = 0;
  for await (const chunk of response.body) {
    total += chunk.length;
    if (total > limit) throw Error('Native download exceeds size limit');
    chunks.push(chunk);
  }
  return Buffer.concat(chunks);
}
function entryFor(manifest) {
  const entry = manifest.platforms?.[platformKey()];
  if (!entry)
    throw Error(`No native artifact for ${platformKey()}; install a release built for this platform.`);
  if (
    manifest.ui !== 'mygo' ||
    manifest.protocol_version !== 1 ||
    typeof manifest.version !== 'string' ||
    !/^[a-zA-Z0-9][a-zA-Z0-9._-]+$/.test(entry.file) ||
    !/^[a-f0-9]{64}$/.test(entry.sha256) ||
    !/^[a-f0-9]{64}$/.test(entry.build_id)
  )
    throw Error('Invalid native manifest');
  return entry;
}
async function verify(binary, manifest) {
  const entry = entryFor(manifest);
  if (hash(await readFile(binary)) !== entry.sha256) throw Error('Native artifact checksum mismatch');
  await chmod(binary, 0o755);
  const info = JSON.parse(
    execFileSync(binary, ['--build-info'], { encoding: 'utf8', timeout: 10000, windowsHide: true }),
  );
  if (info.version !== manifest.version || info.build_id !== entry.build_id)
    throw Error('Native artifact build identity mismatch');
  if (info.ui !== 'mygo' || info.implementation !== 'go') throw Error('Expected a Go/MyGo runtime');
}
export async function ensureRuntime(options = {}) {
  const config = JSON.parse(await readFile(path.join(skillRoot, 'native.json'), 'utf8'));
  const runtimeRoot = path.join(skillRoot, 'runtime');
  const binary = path.join(runtimeRoot, binaryName());
  try {
    const manifest = JSON.parse(await readFile(path.join(runtimeRoot, 'manifest.json'), 'utf8'));
    if (manifest.version !== config.version) throw Error('Installed runtime needs an update');
    await verify(binary, manifest);
  } catch {
    return installRuntime(options);
  }
  return binary;
}
export async function installRuntime({
  manifest: source,
  offline = false,
  rollback = false,
  runtimeRoot = path.join(skillRoot, 'runtime'),
} = {}) {
  await mkdir(runtimeRoot, { recursive: true, mode: 0o700 });
  const current = path.join(runtimeRoot, 'manifest.json');
  const previous = path.join(runtimeRoot, 'manifest.previous.json');
  const config = JSON.parse(await readFile(path.join(skillRoot, 'native.json'), 'utf8'));
  let manifest, bytes;
  if (rollback) {
    manifest = JSON.parse(await readFile(previous, 'utf8'));
    bytes = await readFile(path.join(runtimeRoot, entryFor(manifest).file));
  } else {
    if (!source) {
      if (offline) throw Error('--offline requires --manifest pointing to a local release manifest');
      source = `https://github.com/${config.repository}/releases/download/v${config.version}/manifest.json`;
    }
    const remote = source.startsWith('https://');
    if (offline && remote) throw Error('Offline installation requires local files');
    manifest = JSON.parse(remote ? await download(source, 1024 * 1024) : await readFile(source, 'utf8'));
    if (manifest.version !== config.version) throw Error('Runtime version does not match this skill');
    const entry = entryFor(manifest);
    bytes = remote
      ? await download(new URL(entry.file, source).href, 256 * 1024 * 1024)
      : await readFile(path.join(path.dirname(path.resolve(source)), entry.file));
  }
  const entry = entryFor(manifest);
  if (hash(bytes) !== entry.sha256)
    throw Error('Native artifact checksum mismatch; existing installation is unchanged');
  const candidate = path.join(
    runtimeRoot,
    `.candidate-${randomBytes(8).toString('hex')}${process.platform === 'win32' ? '.exe' : ''}`,
  );
  const stable = path.join(runtimeRoot, binaryName());
  let oldManifest,
    oldBinary,
    replaced = false;
  try {
    await writeFile(candidate, bytes, { mode: 0o755 });
    await verify(candidate, manifest);
    oldManifest = await readOptional(current);
    oldBinary = await readOptional(stable);
    // Keep only the previous verified runtime for rollback. The current
    // binary already lives at the stable path.
    let backup;
    if (oldManifest && oldBinary && !oldBinary.equals(bytes)) {
      let prior;
      try {
        prior = JSON.parse(oldManifest);
      } catch {
        /* A damaged manifest cannot be used for rollback. */
      }
      const old = prior?.platforms?.[platformKey()];
      if (prior?.ui === 'mygo' && old?.sha256 === hash(oldBinary)) {
        old.file = 'previous-runtime' + (process.platform === 'win32' ? '.exe' : '');
        backup = prior;
      }
    }
    // Reinstalling an unchanged runtime must also work while it is open on Windows.
    if (!oldBinary?.equals(bytes)) {
      await rename(candidate, stable);
      replaced = true;
    } else {
      await chmod(stable, 0o755);
    }
    if (backup) {
      await atomic(path.join(runtimeRoot, backup.platforms[platformKey()].file), oldBinary, 0o755);
      await atomic(previous, JSON.stringify(backup, null, 2) + '\n');
    }
    await atomic(current, JSON.stringify(manifest, null, 2) + '\n');
    return stable;
  } catch (error) {
    if (replaced) {
      if (oldBinary) await atomic(stable, oldBinary, 0o755);
      else await rm(stable, { force: true });
      if (oldManifest) await atomic(current, oldManifest);
      else await rm(current, { force: true });
    }
    throw error;
  } finally {
    await rm(candidate, { force: true });
  }
}
if (
  process.argv[1] &&
  (await realpath(process.argv[1]).catch(() => null)) === (await realpath(fileURLToPath(import.meta.url)))
) {
  const args = process.argv.slice(2);
  const index = args.indexOf('--manifest');
  try {
    if (index >= 0 && (!args[index + 1] || args[index + 1].startsWith('--')))
      throw Error('--manifest requires a path or HTTPS URL');
    const options = { manifest: index >= 0 ? args[index + 1] : undefined, offline: args.includes('--offline') };
    console.log(
      await (args.includes('--ensure')
        ? ensureRuntime(options)
        : installRuntime({ ...options, rollback: args.includes('--rollback') })),
    );
  } catch (error) {
    console.error(
      `Native installation failed: ${error.message}\nInstall a published native release, or build from source and pass --manifest /path/to/manifest.json --offline. No alternative backend is installed.`,
    );
    process.exitCode = 1;
  }
}
