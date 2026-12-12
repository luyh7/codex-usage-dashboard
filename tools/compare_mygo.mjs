// Two isolated local servers, identical fixtures. Never reads the user's Codex home.
// node tools/compare_mygo.mjs ./previous-go-build ./dist/codex-usage-dashboard > results.json
import { createHash } from 'node:crypto';
import assert from 'node:assert/strict';
import { spawn, execFileSync } from 'node:child_process';
import { once } from 'node:events';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync, appendFileSync } from 'node:fs';
import { cpus, platform, arch, release } from 'node:os';
import { join, resolve } from 'node:path';
import { createInterface } from 'node:readline';

const [old, current] = process.argv.slice(2).map((p) => resolve(p));
assert(old && current, 'specify old and new binaries');
const zone = 'Asia/Shanghai';
const today = new Date(Date.now() + 8 * 3600e3).toISOString().slice(0, 10);
const day = (n = 0) => new Date(Date.parse(today) - 86400e3 * n).toISOString().slice(0, 10);
const stamp = today + 'T00:00:00+08:00';
const directory = resolve('output');
mkdirSync(directory, { recursive: true });
const root = mkdtempSync(join(directory, 'compare-'));
const mib = (n) => Math.round((n / 1024) * 100) / 100;
const rss = (pid) => mib(Number(execFileSync('ps', ['-p', String(pid), '-o', 'rss='])));
const du = (path) => mib(Number(String(execFileSync('du', ['-sk', path])).split(/\s/)[0]));
const median = (samples) => {
  const sorted = [...samples].sort((a, b) => a - b);
  return +((sorted[Math.floor((sorted.length - 1) / 2)] + sorted[Math.floor(sorted.length / 2)]) / 2).toFixed(
    3,
  );
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const built = (bin) => JSON.parse(execFileSync(bin, ['--build-info']));
const json = (o) => JSON.stringify(o);
const usage = (n) => ({
  input_tokens: 1000 * n,
  output_tokens: 120 * n,
  cached_input_tokens: 600 * n,
  reasoning_output_tokens: 40 * n,
  total_tokens: 1120 * n,
});
const event = (n) => ({
  timestamp: new Date(Date.parse(stamp) + n * 1000).toISOString(),
  type: 'event_msg',
  payload: { type: 'token_count', info: { total_token_usage: usage(n), last_token_usage: usage(1) } },
});
function fixture(dir, remote) {
  const state = join(dir, 'state'),
    home = join(dir, 'home');
  mkdirSync(join(home, 'sessions'), { recursive: true });
  mkdirSync(join(state, 'remotes'), { recursive: true });
  writeFileSync(
    join(state, 'preferences.json'),
    json({ schema_version: 1, timezone: zone, language: 'zh', codex_homes: [home] }),
  );
  if (remote === 'long') {
    const payload = { id: 'long', cwd: '/demo/long', model: 'gpt-5' };
    const first = json({ type: 'session_meta', timestamp: stamp, payload });
    const ctx = json({ type: 'turn_context', timestamp: stamp, payload: { model: payload.model } });
    const rows = Array.from({ length: 10000 }, (_, i) => json(event(i + 1))).join('\n');
    writeFileSync(join(home, 'sessions', 'rollout-long.jsonl'), [first, ctx, rows, ''].join('\n'));
    return;
  }
  if (!remote) {
    const rows = Array.from({ length: 80 }, (_, i) => json(event(i + 1))).join('\n');
    for (let i = 0; i < 160; i++) {
      const payload = { id: 'local-' + i, cwd: '/demo/' + (i % 8), model: 'gpt-5' };
      const first = json({ type: 'session_meta', timestamp: stamp, payload });
      const ctx = json({ type: 'turn_context', timestamp: stamp, payload: { model: payload.model } });
      writeFileSync(join(home, 'sessions', 'rollout-' + i + '.jsonl'), [first, ctx, rows, ''].join('\n'));
    }
    return;
  }
  const sessions = [],
    details_by_uid = {};
  for (const size of [1000, 500, 100, ...Array(420).fill(20)]) {
    const project = 'demo-' + size + '-group-' + String(sessions.length).padStart(5, '0');
    for (let j = 0; j < size; j++) {
      const i = sessions.length,
        uid = 'sample-' + String(i).padStart(5, '0');
      const model = i % 2 === 0 ? 'gpt-5' : 'gpt-5.4';
      const s = {
        uid,
        session_id: uid,
        root_session_id: uid,
        title: uid,
        project,
        cwd: '/demo/' + project,
        project_root: '/demo/' + project,
        model,
        models: [model],
        source: 'active',
        created_at: stamp,
        start_at: stamp,
        end_at: stamp,
        last_usage_at: stamp,
        updated_at: stamp,
        total_token_usage: usage(1),
        token_event_count: 1,
        turn_count: 1,
      };
      sessions.push(s);
      details_by_uid[uid] = {
        ...s,
        tasks: [],
        timeline: [{ timestamp: stamp, model, total_token_usage: usage(1), last_token_usage: usage(1) }],
      };
    }
  }
  const snapshot = { generated_at: stamp, summary: { usage: usage(10000) }, sessions, details_by_uid };
  const doc = {
    schema: 'cousash.remote-snapshot',
    version: 1,
    device: { short_code: 'perf-synthetic', label: 'Synthetic' },
    imported_at: stamp,
    exported_at: stamp,
    snapshot,
  };
  writeFileSync(join(state, 'remotes', 'perf-synthetic.json'), json(doc));
}

async function server(bin, dir, run, desktop = false) {
  const home = join(dir, 'home'),
    state = join(dir, 'state');
  const id = built(bin).build_id;
  const start = performance.now();
  const p = spawn(bin, [...(desktop ? [] : ['--serve', '--port', '0']), '--codex-home', home], {
    stdio: ['ignore', 'pipe', 'inherit'],
    env: {
      ...process.env,
      HOME: dir,
      XDG_CACHE_HOME: join(dir, 'cache'),
      TZ: zone,
      COUSASH_CONFIG_DIR: state,
      CODEX_HOME: home,
    },
  });
  const exit = once(p, 'exit');
  const timeout = setTimeout(() => p.kill('SIGKILL'), 120000);
  const lines = createInterface({ input: p.stdout });
  try {
    const [line] = await Promise.race([
      once(lines, 'line'),
      exit.then(() => {
        throw Error('exited early');
      }),
    ]);
    const base = line.match(/http:\/\/127\.0\.0\.1:\d+/)?.[0];
    assert(base, line);
    const get = async (kind = 'projects', q = {}, code = 200) => {
      const path =
        '/api/v2/' +
        kind +
        '?' +
        new URLSearchParams({
          period: 'all',
          timezone: zone,
          sort: 'updated',
          ascending: false,
          limit: kind === 'sessions' ? 100 : 30,
          ...q,
        });
      const t = performance.now();
      const res = await fetch(base + path);
      const body = await res.text();
      const ms = +(performance.now() - t).toFixed(3);
      assert.equal(res.status, code, body.slice(0, 160));
      return { ms, page: body ? JSON.parse(body).page : null, bytes: Buffer.byteLength(body) };
    };
    for (;;) {
      const h = await (await fetch(base + '/api/health')).json();
      assert.equal(h.build_id, id);
      if (h.index.phase === 'ready') break;
      assert.notEqual(h.index.phase, 'error', json(h.index));
      await sleep(5);
    }
    const ready = +(performance.now() - start).toFixed(2);
    if (desktop) return await run({ pid: p.pid });
    const first = await get();
    await sleep(120);
    const memory = rss(p.pid);
    return await run({ ready, first, memory, get, base, pid: p.pid });
  } finally {
    lines.close();
    if (p.exitCode === null) p.kill('SIGINT');
    const end = setTimeout(() => p.kill('SIGKILL'), 3500);
    await exit;
    clearTimeout(end);
    clearTimeout(timeout);
  }
}

const results = {
  platform: platform(),
  arch: arch(),
  release: release(),
  cpu: cpus()[0].model,
  day: today,
  variants: {},
};
const initial = [old, current];
const variants = ['previous', 'mygo'];
for (const bin of initial) assert.equal(built(bin).ui, 'mygo');
for (const [i, bin] of initial.entries())
  results.variants[variants[i]] = { build: built(bin), samples: {}, checks: {} };
function record(o, name, value) {
  (o.samples[name] ??= []).push(value);
}
function check(o, name, page, count, n = count) {
  const summary = page.summary;
  assert.equal(summary.session_count, count);
  assert.equal(summary.usage.total_tokens, usage(n).total_tokens);
  const data = {
    count,
    rows: page.total,
    tokens: summary.usage.total_tokens,
    cost: summary.estimated_cost_usd,
  };
  if (o.checks[name]) assert.deepEqual(o.checks[name], data);
  o.checks[name] = data;
}

async function queries(o, dir, bin) {
  await server(bin, dir, async ({ ready, first, get, memory, pid, base }) => {
    record(o, 'remoteReadyMs', ready);
    record(o, 'remoteFirstPageMs', first.ms);
    record(o, 'remoteRssMiB', memory);
    check(o, 'remote', first.page, 10000);
    {
      const project = first.page.items.find((p) => p.session_count === 1000);
      assert(project, 'the largest project must be on the first page');
      const params = new URLSearchParams({ revision: first.page.revision, project: project.key, limit: 5 });
      for (const name of ['expandFirstMs', 'expandAgainMs']) {
        const start = performance.now();
        const response = await fetch(base + '/api/v2/project-tasks?' + params);
        const page = await response.json();
        record(o, name, +(performance.now() - start).toFixed(3));
        assert.equal(page.total, 1000);
        assert.equal(page.items.length, 5);
        assert.equal(page.summary.usage.total_tokens, usage(1000).total_tokens);
      }
    }
    for (let i = 0; i < 13; i++) {
      const a = await get('projects');
      const b = await get('projects', { if_query_token: a.page.query_token }, 204);
      const c = await get('projects', { search: 'sample-' + (6914 + i).toString().padStart(5, '0') });
      assert.equal(c.page.summary.session_count, 1);
      if (i >= 2) {
        record(o, 'repeatPageMs', a.ms);
        record(o, 'unchangedMs', b.ms);
        record(o, 'newSearchMs', c.ms);
      }
    }
    for (let i = 1; i <= 6; i++) {
      const q = { period: 'custom', start: day(i), end: today, model: 'gpt-5' };
      const a = await get('projects', q);
      const b = await get('projects', q);
      check(o, 'filter', a.page, 5000);
      assert.equal(a.page.query_token, b.page.query_token);
      if (i >= 2) {
        record(o, 'newFilterMs', a.ms);
        record(o, 'repeatFilterMs', b.ms);
      }
    }
    await sleep(250);
    record(o, 'afterFiltersRssMiB', rss(pid));
    for (let i = 0; i < 3; i++) {
      await get('sessions');
      const expensive = get('projects', { period: 'custom', start: day(14 + i), end: today, model: 'gpt-5' });
      await sleep(10);
      const concurrent = await get('sessions');
      await expensive;
      assert.equal(concurrent.page.summary.session_count, 10000);
      record(o, 'sessionsDuringFilterMs', concurrent.ms);
    }
  });
}
async function local(o, dir, bin) {
  const measure = async (name, n) =>
    server(bin, dir, async ({ ready, first, memory }) => {
      check(o, name, first.page, 160, n);
      record(o, name + 'ReadyMs', ready);
      record(o, name + 'PageMs', first.ms);
      record(o, name + 'RssMiB', memory);
    });
  await measure('cold', 12800);
  await measure('restart', 12800);
  appendFileSync(join(dir, 'home/sessions/rollout-0.jsonl'), json(event(81)) + '\n');
  await measure('appended', 12801);
  record(o, 'stateMiB', du(join(dir, 'state')));
}

// Measure the timeline each client needs, including transport and JSON.parse.
// Hash every displayed value, independently of the wire format.
async function longSession(o, dir, bin) {
  fixture(dir, 'long');
  await server(bin, dir, async ({ get, base }) => {
    const { page } = await get('sessions');
    const q = new URLSearchParams({
      id: page.items[0].uid,
      timeline: 'compact',
      snapshot_token: page.revision,
    });
    const url = base + '/api/v2/session?' + q;
    for (let i = 0; i < 4; i++) {
      const start = performance.now();
      const res = await fetch(url);
      const body = await res.text();
      const d = JSON.parse(body);
      const ms = +(performance.now() - start).toFixed(3);
      assert.equal(res.status, 200);
      assert.equal(d.revision, page.revision);
      assert.equal(d.total_token_usage.total_tokens, usage(10000).total_tokens);
      record(o, 'detailBytes', Buffer.byteLength(body));
      record(o, 'detailReadMs', ms);
      if (i !== 0) continue;
      const rows = d.times.map((t, j) => [t, d.event_models[j], d.deltas[j], d.totals[j]]);
      assert.equal(rows.length, 10000);
      assert.equal(rows.at(-1)[3], usage(10000).total_tokens);
      const digest = createHash('sha256').update(json(rows)).digest('hex');
      if (o.checks.timeline) assert.equal(digest, o.checks.timeline);
      o.checks.timeline = digest;
    }
  });
}

try {
  for (let round = 0; round < Number(process.env.ROUNDS || 3); round++) {
    for (const i of round % 2 ? [1, 0] : [0, 1]) {
      const name = variants[i],
        bin = initial[i],
        o = results.variants[name];
      console.error('round', round + 1, name);
      const dir = join(root, name + round),
        logs = dir + '-logs';
      fixture(dir, true);
      await queries(o, dir, bin);
      fixture(logs, false);
      await local(o, logs, bin);
      await longSession(o, dir + '-long', bin);
      if (process.env.PLAYWRIGHT_MODULE) {
        await server(bin, dir, ({ base }) => browserRun(o, base));
      }
      if (process.env.NATIVE_WINDOW) {
        await server(
          bin,
          dir,
          async ({ pid }) => {
            await sleep(3000);
            record(o, 'nativeRssMiB', rss(pid));
          },
          true,
        );
      }
    }
  }
  for (const o of Object.values(results.variants)) {
    o.median = Object.fromEntries(Object.entries(o.samples).map(([k, v]) => [k, median(v)]));
    console.error(o.median, o.checks);
  }
  assert.deepEqual(results.variants.mygo.checks, results.variants[variants[0]].checks);
  console.log(JSON.stringify(results, null, 2));
} finally {
  rmSync(root, { recursive: true, force: true });
}

async function browserRun(o, base) {
  const { chromium } = await import(process.env.PLAYWRIGHT_MODULE);
  const browser = await chromium.launch({
    headless: true,
    executablePath: process.env.CHROMIUM_PATH || undefined,
  });
  try {
    results.chromium = browser.version();
    const cdp = await browser.newBrowserCDPSession();
    const browserRSS = async () => {
      const { processInfo } = await cdp.send('SystemInfo.getProcessInfo');
      const ids = processInfo.map((p) => p.id).join(',');
      const sizes = String(execFileSync('ps', ['-p', ids, '-o', 'rss=']))
        .trim()
        .split(/\s+/);
      return mib(sizes.map(Number).reduce((a, b) => a + b, 0));
    };
    const page = await browser.newPage({
      viewport: { width: 1360, height: 850 },
      locale: 'zh-CN',
      timezoneId: zone,
    });
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    await page.addInitScript(() => {
      window.addEventListener('keydown', () => (window.lastKey = performance.now()), true);
      new PerformanceObserver((list) => {
        if (list.getEntries().some((r) => r.name.includes('sample-06914'))) {
          const lastKey = window.lastKey;
          requestAnimationFrame(() =>
            requestAnimationFrame(() => (window.afterSearchFrames = performance.now() - lastKey)),
          );
        }
        if (list.getEntries().some((r) => r.name.includes('/api/v2/projects?'))) {
          requestAnimationFrame(() =>
            requestAnimationFrame(() => {
              window.afterListFrames ??= performance.now();
            }),
          );
        }
      }).observe({ type: 'resource', buffered: true });
    });
    for (const phase of ['first', 'reload']) {
      if (phase === 'first') await page.goto(base);
      else await page.reload();
      await page.waitForFunction(() => window.afterListFrames > 0, null, { timeout: 12000 });
      await sleep(650);
      const data = await page.evaluate(() => ({
        time: window.afterListFrames,
        paint: performance.getEntriesByName('first-contentful-paint')[0]?.startTime,
        bytes: performance
          .getEntriesByType('resource')
          .filter((r) => !r.name.includes('/api/'))
          .reduce((n, r) => n + r.transferSize, 0),
      }));
      if (data.paint) record(o, phase + 'ContentPaintMs', +data.paint.toFixed(2));
      record(o, phase + 'ListFramesMs', +data.time.toFixed(2));
      record(o, phase + 'ResourceKiB', Math.round(data.bytes / 1024));
      record(o, phase + 'ChromiumRssMiB', await browserRSS());
      if (phase === 'first' && process.env.SAVE_SCREENSHOTS) {
        mkdirSync(join(directory, 'verification'), { recursive: true });
        const name = 'bench-' + o.build.ui + '-' + o.build.build_id.slice(0, 8) + '.png';
        await page.screenshot({ path: join(directory, 'verification', name) });
      }
    }
    await page.mouse.click(310, 39, { delay: 80 });
    const res = page.waitForResponse(
      (r) => r.url().includes('sample-06914') && r.url().includes('/projects?'),
      { timeout: 8000 },
    );
    await page.keyboard.type('sample-06914', { delay: 18 });
    const pageData = await (await res).json();
    assert.equal(pageData.page.summary.session_count, 1);
    await page.waitForFunction(() => window.afterSearchFrames > 0, null, { timeout: 4000 });
    record(o, 'searchFramesMs', +(await page.evaluate(() => window.afterSearchFrames)).toFixed(2));
    assert.deepEqual(errors, []);
  } finally {
    await browser.close();
  }
}
