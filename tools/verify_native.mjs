#!/usr/bin/env node
// Use the same isolated installation test for a local candidate and a published release.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { createHash } from 'node:crypto';
import { mkdtemp, mkdir, readFile, writeFile, rm, realpath } from 'node:fs/promises';
import { setTimeout as sleep } from 'node:timers/promises';
import { createInterface } from 'node:readline';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { platformKey, binaryName } from '../skills/codex-usage-dashboard/scripts/install_runtime.mjs';
import { checkRelease, platforms } from './check_release.mjs';
import { nativeAssetName, desktopAssetName } from './release-names.mjs';

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const { version, repository } = await checkRelease(process.env.RELEASE_TAG);
const key = platformKey();
const published = process.argv.includes('--published');
const release = `https://github.com/${repository}/releases/download/v${version}/`;
const local = path.resolve(process.env.RELEASE_DIR || path.join(root, 'dist/release'));
const sha = (data) => createHash('sha256').update(data).digest('hex');
async function asset(name) {
  if (!published) return readFile(path.join(local, name));
  const r = await fetch(release + name, { signal: AbortSignal.timeout(120000) });
  assert.equal(r.status, 200, 'Missing release asset ' + name);
  return Buffer.from(await r.arrayBuffer());
}
const manifestBytes = await asset('manifest.json');
const manifest = JSON.parse(manifestBytes);
assert.equal(manifest.version, version);
assert.equal(manifest.protocol_version, 1);
assert.equal(manifest.ui, 'mygo');
const sums = (await asset('SHA256SUMS')).toString().split(/\r?\n/);
if (published) {
  assert.deepEqual(Object.keys(manifest.platforms).sort(), [...platforms].sort());
  assert(sums.includes(sha(manifestBytes) + '  manifest.json'));
}
const entry = manifest.platforms[key];
assert.equal(entry.file, nativeAssetName(version, key));
assert.match(entry.build_id, /^[a-f0-9]{64}$/);
async function verify(item) {
  const content = await asset(item.file);
  assert.equal(sha(content), item.sha256);
  assert(sums.includes(item.sha256 + '  ' + item.file));
}
await verify(entry);
if (published || entry.desktop) {
  assert.equal(entry.desktop.file, desktopAssetName(version, key));
  await verify(entry.desktop);
  if (key.startsWith('darwin-')) {
    assert.equal(entry.update.file, entry.desktop.file.replace(/\.dmg$/, '.app.tar.gz'));
    await verify(entry.update);
  }
  if (published) {
    const feed = await asset('latest.json');
    const update = entry.update || entry.desktop;
    const platform = key.replace('-arm64', '-aarch64').replace('-x64', '-x86_64');
    const info = JSON.parse(feed);
    assert.equal(info.version, version);
    assert.equal(info.platforms[platform].url, release + update.file);
    assert(sums.includes(sha(feed) + '  latest.json'));
    const sig = await asset(update.file + '.sig');
    assert(sums.includes(sha(sig) + '  ' + update.file + '.sig'));
    assert.equal(info.platforms[platform].signature, sig.toString().trim());
  }
}

await mkdir(path.join(root, 'output'), { recursive: true });
const tmp = await realpath(await mkdtemp(path.join(root, 'output', 'native-')));
const home = path.join(tmp, 'Codex Home');
const env = { ...process.env, CODEX_HOME: home, COUSASH_CONFIG_DIR: path.join(tmp, 'state'), TZ: 'UTC' };
const skill = path.join(home, 'skills/codex-usage-dashboard');
const installed = path.join(skill, 'runtime', binaryName());
const install = [path.join(root, 'bin/install.js')];
if (!published) install.push('--runtime-manifest', path.join(local, 'manifest.json'), '--offline');
const run = (file, args, vars = env) =>
  execFileSync(file, args, { env: vars, cwd: tmp, encoding: 'utf8', timeout: 120000, windowsHide: true });
const standalone = { ...env, PATH: path.join(tmp, 'no-interpreters') };

// Opt in for a real browser run without adding a dependency to the Go build.
async function checkBrowser(base) {
  const { chromium } = await import(process.env.PLAYWRIGHT_MODULE);
  const browser = await chromium.launch({
    headless: true,
    executablePath: process.env.CHROMIUM_PATH || undefined,
  });
  try {
    const page = await browser.newPage({
      viewport: { width: 1536, height: 960 },
      locale: 'zh-CN',
      timezoneId: 'UTC',
    });
    page.setDefaultTimeout(12000);
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    const result = (query) =>
      page.waitForResponse((r) => {
        const url = new URL(r.url());
        return (
          url.pathname === '/api/v2/projects' && url.searchParams.get('search') === query && r.status() === 200
        );
      });
    const first = result(null);
    await page.goto(base + '/?period=all');
    assert.equal((await (await first).json()).page.summary.usage.total_tokens, 12);
    await page.waitForSelector('#mygo canvas', { state: 'visible' });
    await page.waitForSelector('#loading', { state: 'detached' });
    // MyGo draws the project row and the search field on a single canvas.
    await page.evaluate(
      () => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => done(true)))),
    );
    await page.mouse.move(640, 426);
    await page.waitForFunction(() => document.getElementById('usage-hint')?.textContent === '1.6 tok/s');
    await page.mouse.click(310, 39, { delay: 80 });
    const search = result('no-matching-session');
    await page.keyboard.type('no-matching-session', { delay: 18 });
    assert.equal((await (await search).json()).page.summary.session_count, 0);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.waitForFunction(
      () => document.querySelector('#mygo canvas')?.getBoundingClientRect().width <= 390,
    );
    assert.deepEqual(errors, []);
    console.log('Chromium passed desktop rendering, speed hint, search and narrow layout');
  } finally {
    await browser.close();
  }
}

async function smoke() {
  const child = spawn(installed, ['--serve', '--port', '0', '--codex-home', home], {
    cwd: tmp,
    env: standalone,
    stdio: ['ignore', 'pipe', 'inherit'],
    windowsHide: true,
  });
  const exit = once(child, 'exit');
  const lines = createInterface({ input: child.stdout });
  const timeout = setTimeout(() => child.kill('SIGKILL'), 45000);
  try {
    const [line] = await Promise.race([
      once(lines, 'line'),
      exit.then(() => {
        throw Error('Server exited early');
      }),
    ]);
    const base = line.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0];
    assert(base, line);
    let health;
    for (let n = 0; n < 200; n++) {
      health = await (await fetch(base + '/api/health')).json();
      if (health.index.phase !== 'loading') break;
      await sleep(50);
    }
    assert.equal(health.index.phase, 'ready');
    assert.equal(health.pid, child.pid);
    assert.equal(health.build_id, entry.build_id);
    assert.equal(health.version, version);
    assert.equal(health.ui, 'mygo');
    assert.deepEqual(health.codex_homes, [home]);
    const page = await fetch(base + '/');
    assert((await page.text()).includes('/boot.js'));
    for (const file of ['/wasm_exec.js', '/boot.js', '/mark.svg', '/wordmark.svg', '/app.wasm']) {
      const r = await fetch(base + file);
      assert.equal(r.status, 200, file);
      const bytes = await r.arrayBuffer();
      assert(bytes.byteLength > 0);
      if (file === '/app.wasm') assert(WebAssembly.validate(bytes));
    }
    const list = await (await fetch(base + '/api/v2/projects?period=all')).json();
    assert.equal(list.page.summary.usage.total_tokens, 12);
    if (process.env.PLAYWRIGHT_MODULE) await checkBrowser(base);
  } finally {
    lines.close();
    if (child.exitCode === null) child.kill();
    await exit;
    clearTimeout(timeout);
  }
}

try {
  await mkdir(path.join(home, 'sessions'), { recursive: true });
  const rows = [
    {
      type: 'session_meta',
      timestamp: '2026-09-30T23:59:55Z',
      payload: { id: 'fixture', cwd: '/demo', model: 'gpt-5' },
    },
    { type: 'turn_context', timestamp: '2026-09-30T23:59:56Z', payload: { model: 'gpt-5' } },
    {
      timestamp: '2026-10-01T00:00:00Z',
      type: 'event_msg',
      payload: {
        type: 'item_completed',
        item: { type: 'AgentMessage' },
        started_at_ms: Date.parse('2026-09-30T23:59:58.750Z'),
      },
    },
    {
      timestamp: '2026-10-01T00:00:00Z',
      type: 'event_msg',
      payload: {
        type: 'token_count',
        info: {
          last_token_usage: { input_tokens: 10, output_tokens: 2, total_tokens: 12 },
          total_token_usage: { input_tokens: 10, output_tokens: 2, total_tokens: 12 },
        },
      },
    },
  ];
  await writeFile(
    path.join(home, 'sessions', 'rollout-fresh.jsonl'),
    rows.map((row) => JSON.stringify(row)).join('\n') + '\n',
  );
  run(process.execPath, install);
  assert.equal(sha(await readFile(installed)), entry.sha256);
  const ensure = [path.join(skill, 'scripts/install_runtime.mjs'), '--ensure'];
  assert.equal(run(process.execPath, ensure).trim(), installed);
  assert.deepEqual(JSON.parse(run(installed, ['--build-info'], standalone)), {
    version,
    ui: 'mygo',
    implementation: 'go',
    build_id: entry.build_id,
  });
  assert.equal(JSON.parse(run(installed, ['--once', '--json'], standalone)).summary.usage.total_tokens, 12);
  await smoke();
  if (published) {
    await writeFile(
      path.join(skill, 'runtime', 'manifest.json'),
      JSON.stringify({ ...manifest, version: '0.0.0' }),
    );
    assert.equal(run(process.execPath, ensure).trim(), installed);
    assert.equal(sha(await readFile(installed)), entry.sha256);
    await writeFile(
      path.join(root, 'output', 'published-' + key + '.json'),
      JSON.stringify({ version, key, entry, passed: true }, null, 2),
    );
  } else {
    run(process.execPath, install);
    assert.equal(run(process.execPath, ensure).trim(), installed);
    // A corrupt local manifest can be repaired from the matching offline candidate.
    await writeFile(path.join(skill, 'runtime', 'manifest.json'), '{');
    assert.equal(
      run(process.execPath, [...ensure, '--manifest', path.join(local, 'manifest.json'), '--offline']).trim(),
      installed,
    );
    const broken = path.join(tmp, 'manifest.json');
    await writeFile(broken, JSON.stringify(manifest));
    await writeFile(path.join(tmp, entry.file), 'invalid');
    assert.throws(
      () =>
        execFileSync(process.execPath, [install[0], '--runtime-manifest', broken, '--offline'], {
          env,
          stdio: 'pipe',
          timeout: 15000,
        }),
      /checksum mismatch/,
    );
    assert.equal(sha(await readFile(installed)), entry.sha256);
  }
  console.log('Verified', version, key, entry.build_id);
} finally {
  await rm(tmp, { recursive: true, force: true });
}
