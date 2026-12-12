import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = new URL('../', import.meta.url);
const json = async (file) => JSON.parse(await readFile(new URL(file, root), 'utf8'));
export const platforms = ['linux-x64', 'windows-x64', 'darwin-x64', 'darwin-arm64'];

export async function checkRelease(tag) {
  const config = await json('skills/codex-usage-dashboard/native.json');
  const version = config.version;
  assert.match(version, /^\d+\.\d+\.\d+(?:-dev)?$/, 'Expected x.y.z or x.y.z-dev');
  assert.equal((await json('package.json')).version, version, 'Installer and skill versions differ');
  const model = await readFile(new URL('internal/model/types.go', root), 'utf8');
  assert.equal(
    model.match(/^const DashboardVersion = "([^"]+)"/m)?.[1],
    version,
    'Go and skill versions differ',
  );
  if (tag) assert.equal(tag, `v${version}`, 'Tag must match the release version');
  const notes = await readFile(new URL(`docs/releases/v${version}.md`, root), 'utf8');
  assert(
    notes.replaceAll('\r\n', '\n').startsWith(`# ${version}\n`),
    'Release notes must start with the matching version',
  );
  return config;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const config = await checkRelease(process.argv[2] || process.env.RELEASE_TAG);
  console.log(
    `Release ${config.version}: versions and release notes match; platforms: ${platforms.join(', ')}`,
  );
}
