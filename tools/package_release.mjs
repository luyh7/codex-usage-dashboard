#!/usr/bin/env node
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFile, writeFile, mkdir, copyFile, chmod } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { platformKey, binaryName } from '../skills/codex-usage-dashboard/scripts/install_runtime.mjs';
import { checkRelease, platforms } from './check_release.mjs';
import { nativeAssetName, desktopAssetName } from './release-names.mjs';
import { packageDesktop } from './package_desktop.mjs';

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const args = process.argv.slice(2);
const flag = args.indexOf('--output');
if (flag >= 0 && !args[flag + 1]) throw Error('Missing directory after --output');
const output = flag < 0 ? path.join(root, 'dist/release') : path.resolve(args[flag + 1]);
const { version } = await checkRelease(process.env.RELEASE_TAG);
const key = platformKey();
assert(platforms.includes(key), 'Unsupported platform: ' + key);
if (process.env.RELEASE_PLATFORM)
  assert.equal(key, process.env.RELEASE_PLATFORM, 'Runner architecture mismatch');
if (!args.includes('--skip-build'))
  execFileSync('go', ['run', './tools/gobuild'], { cwd: root, stdio: 'inherit' });
const desktop = path.join(root, 'dist', binaryName());
const binary = process.platform === 'win32' ? desktop.replace(/\.exe$/, '-cli.exe') : desktop;
const info = JSON.parse(execFileSync(binary, ['--build-info'], { encoding: 'utf8' }));
assert.equal(info.ui, 'mygo');
assert.equal(info.implementation, 'go');
assert.equal(info.version, version);
assert.match(info.build_id, /^[a-f0-9]{64}$/);
await mkdir(output, { recursive: true });
const hash = async (file) =>
  createHash('sha256')
    .update(await readFile(path.join(output, file)))
    .digest('hex');
const file = nativeAssetName(version, key);
await copyFile(binary, path.join(output, file));
await chmod(path.join(output, file), 0o755);
const entry = { file, sha256: await hash(file), build_id: info.build_id };
const manifest = { version, protocol_version: 1, ui: info.ui, platforms: { [key]: entry } };
const files = [entry];
if (args.includes('--desktop')) {
  const name = desktopAssetName(version, key);
  if (desktop !== binary) {
    const gui = JSON.parse(execFileSync(desktop, ['--build-info'], { encoding: 'utf8' }));
    assert.deepEqual(gui, info, 'Windows desktop and CLI must be built together');
    // The PE subsystem controls whether Explorer allocates a console.
    for (const [file, subsystem] of [[desktop, 2], [binary, 3]]) {
      const pe = await readFile(file);
      const header = pe.readUInt32LE(0x3c);
      assert.equal(pe.readUInt16LE(header + 92), subsystem, 'Wrong Windows subsystem: ' + file);
    }
  }
  await packageDesktop(root, desktop, version, path.join(output, name));
  entry.desktop = { file: name, sha256: await hash(name) };
  files.push(entry.desktop);
  if (key.startsWith('darwin-')) {
    const file = name.replace(/\.dmg$/, '.app.tar.gz');
    entry.update = { file, sha256: await hash(file) };
    files.push(entry.update);
  }
}
await writeFile(path.join(output, 'manifest.json'), JSON.stringify(manifest, null, 2) + '\n');
await writeFile(path.join(output, 'SHA256SUMS'), files.map((e) => e.sha256 + '  ' + e.file + '\n').join(''));
console.log('Packaged', key, version, info.build_id, output);
