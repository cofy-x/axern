#!/usr/bin/env node
import { spawn, spawnSync } from 'node:child_process';
import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, join, normalize, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const docsDir = fileURLToPath(new URL('..', import.meta.url));
const distDir = join(docsDir, 'dist');

const CHROME_CANDIDATES = [
  process.env.CHROME_BIN,
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
].filter(Boolean);

function findChrome() {
  for (const candidate of CHROME_CANDIDATES) {
    const probe = spawnSync(candidate, ['--version'], { stdio: 'ignore' });
    if (!probe.error && probe.status === 0) return candidate;
  }
  return null;
}

const CHECKS = {
  'no-overflow': `
    const root = doc.scrollingElement;
    if (root.scrollWidth > root.clientWidth + 1) {
      fail('no-overflow', 'scrollWidth=' + root.scrollWidth + ' clientWidth=' + root.clientWidth);
    }`,
  'cards-aligned': `
    const cards = [...doc.querySelectorAll('.ax-workload-grid--paths article')];
    const tops = cards.map((card) => Math.round(card.getBoundingClientRect().top));
    if (cards.length > 1 && Math.max(...tops) - Math.min(...tops) > 1) {
      fail('cards-aligned', 'card tops: ' + tops.join(','));
    }`,
  'scene-modes': `
    const scene = doc.querySelector('[data-sandbox-scene]');
    const agent = doc.querySelector('[data-scene-mode="AGENT"]');
    const batch = doc.querySelector('[data-scene-mode="BATCH"]');
    const background = getComputedStyle(scene).backgroundImage;
    batch.click();
    if (scene.dataset.mode !== 'BATCH' || batch.getAttribute('aria-pressed') !== 'true'
        || !scene.querySelector('[data-scene-context]').textContent.includes('CONCURRENT RUNS')
        || scene.querySelector('[data-result-value]').textContent !== '31 OK / 1 FAILED'
        || getComputedStyle(scene).backgroundImage === background) {
      fail('scene-modes', 'Concurrent Runs control did not select its scene');
    }
    batch.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowLeft', bubbles: true}));
    if (scene.dataset.mode !== 'AGENT' || agent.getAttribute('aria-pressed') !== 'true'
        || doc.activeElement !== agent) {
      fail('scene-modes', 'arrow key did not select and focus Agent Sandbox');
    }`,
  'code-examples': `
    const tabs = [...doc.querySelectorAll('.ax-code [role="tab"]')];
    let copied;
    Object.defineProperty(frame.contentWindow.navigator, 'clipboard', {
      configurable: true, value: { writeText(text) { copied = text; return Promise.resolve(); } },
    });
    if (tabs.length !== 4) fail('code-examples', 'expected the CLI and three SDK tabs');
    if (!tabs[0]?.closest('[role="tablist"]')?.getAttribute('aria-label')) {
      fail('code-examples', 'expected a named code language tablist');
    }
    for (const tab of tabs) {
      tab.click();
      const panel = doc.querySelector(tab.hash);
      const lines = [...panel.querySelectorAll('.ec-line')];
      const gutter = lines[0] && frame.contentWindow.getComputedStyle(lines[0], '::before');
      if (panel.hidden || !gutter?.content.includes('counter(')) {
        fail('code-examples', 'missing selected panel or line numbers for ' + tab.textContent.trim());
      }
      copied = undefined;
      panel.querySelector('.copy button')?.click();
      const displayed = lines.map(line => line.querySelector('.code').textContent.replace(/\\n$/, '')).join('\\n');
      if (lines.length < 2 || copied !== displayed) {
        fail('code-examples', 'copy differs from displayed lines for ' + tab.textContent.trim());
      }
    }
    tabs[0]?.click();
    for (const [tab, key, expected] of [[tabs[0], 'ArrowLeft', tabs.at(-1)], [tabs.at(-1), 'ArrowRight', tabs[0]]]) {
      tab.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }));
      if (doc.activeElement !== expected || expected.getAttribute('aria-selected') !== 'true') {
        fail('code-examples', 'keyboard navigation did not wrap on ' + key);
      }
    }`,
  'sidebar-groups': `
    const nav = doc.querySelector('nav');
    const text = nav ? nav.textContent : '';
    for (const label of ['Tools', 'Workloads', 'SDK Guides', 'Data and Config', 'Identity and Access']) {
      if (!text.includes(label)) fail('sidebar-groups', 'missing group: ' + label);
    }`,
};

const CASES = [
  { path: '/', width: 390, theme: 'dark', checks: ['no-overflow', 'scene-modes', 'code-examples'], flags: ['--disable-webgl', '--force-prefers-reduced-motion'] },
  { path: '/', width: 1500, theme: 'light', checks: ['no-overflow', 'cards-aligned', 'code-examples'] },
  { path: '/', width: 2560, theme: 'dark', checks: ['no-overflow', 'cards-aligned', 'code-examples'] },
  { path: '/zh-cn/', width: 390, theme: 'light', checks: ['no-overflow', 'scene-modes', 'code-examples'], flags: ['--disable-webgl'] },
  { path: '/zh-cn/', width: 1500, theme: 'dark', checks: ['no-overflow', 'cards-aligned', 'code-examples'] },
  { path: '/guides/run/', width: 390, checks: ['no-overflow'] },
  { path: '/guides/run/', width: 2560, checks: ['no-overflow', 'sidebar-groups'] },
  { path: '/zh-cn/guides/run/', width: 2560, checks: ['no-overflow'] },
];

function wrapperPage(caseDef) {
  const checks = caseDef.checks.map((name) => CHECKS[name]).join('\n');
  return `<!doctype html>
<html><body>
<iframe id="f" src="${caseDef.path}" style="width:${caseDef.width}px;height:900px;border:0"></iframe>
<pre id="out">pending</pre>
<script>
const failures = [];
const fail = (check, detail) => failures.push(check + ': ' + detail);
const frame = document.getElementById('f');
frame.addEventListener('load', () => {
  setTimeout(() => {
    const doc = frame.contentDocument;
    if (${Boolean(caseDef.theme)}) doc.documentElement.dataset.theme = ${JSON.stringify(caseDef.theme ?? '')};
    try {
      ${checks}
    } catch (error) {
      fail('browser', error.message);
    }
    document.getElementById('out').textContent = JSON.stringify({ failures });
  }, 1000);
});
</script>
</body></html>`;
}

const MIME = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.mjs': 'text/javascript', '.json': 'application/json', '.svg': 'image/svg+xml', '.png': 'image/png', '.gif': 'image/gif', '.webp': 'image/webp', '.ico': 'image/x-icon', '.woff2': 'font/woff2', '.txt': 'text/plain', '.xml': 'application/xml' };

function runChrome(chrome, args, timeoutMs) {
  return new Promise((resolve) => {
    const child = spawn(chrome, args, { stdio: ['ignore', 'pipe', 'pipe'] });
    let stdout = '';
    let stderr = '';
    const timer = setTimeout(() => {
      child.kill('SIGKILL');
      resolve({ error: new Error('timeout'), stdout, stderr });
    }, timeoutMs);
    child.stdout.on('data', (chunk) => { stdout += chunk; });
    child.stderr.on('data', (chunk) => { stderr += chunk; });
    child.on('error', (error) => {
      clearTimeout(timer);
      resolve({ error, stdout, stderr });
    });
    child.on('close', () => {
      clearTimeout(timer);
      resolve({ error: null, stdout, stderr });
    });
  });
}

async function main() {
  try {
    await readFile(join(distDir, 'index.html'));
  } catch {
    console.error('layout_check_error: missing dist/index.html; run make docs-build first');
    process.exit(2);
  }

  const chrome = findChrome();
  if (!chrome) {
    console.error('layout_check_skipped: no Chrome/Chromium found (set CHROME_BIN)');
    process.exit(2);
  }

  const server = createServer(async (req, res) => {
    const url = new URL(req.url, 'http://localhost');
    if (url.pathname === '/__layout_check__') {
      const caseDef = CASES[Number(url.searchParams.get('case'))];
      if (!caseDef) {
        res.writeHead(400);
        res.end('unknown case');
        return;
      }
      res.writeHead(200, { 'content-type': 'text/html' });
      res.end(wrapperPage(caseDef));
      return;
    }
    const filePath = normalize(
      join(distDir, decodeURIComponent(url.pathname).replace(/\/$/, '/index.html')),
    );
    if (!filePath.startsWith(distDir + sep)) {
      res.writeHead(403);
      res.end('forbidden');
      return;
    }
    try {
      const body = await readFile(filePath);
      res.writeHead(200, { 'content-type': MIME[extname(filePath)] ?? 'application/octet-stream' });
      res.end(body);
    } catch {
      res.writeHead(404);
      res.end('not found');
    }
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const port = server.address().port;

  let failed = 0;
  try {
    for (const [index, caseDef] of CASES.entries()) {
      const target = `http://127.0.0.1:${port}/__layout_check__?case=${index}`;
      const result = await runChrome(
        chrome,
        ['--headless', '--disable-gpu', ...(caseDef.flags ?? []), '--virtual-time-budget=10000',
          `--window-size=${caseDef.width + 110},1000`, '--dump-dom', target],
        60000,
      );
      const pre = /<pre id="out">([\s\S]*?)<\/pre>/.exec(result.stdout ?? '');
      if (result.error || !pre) {
        if (process.env.LAYOUT_CHECK_DEBUG) {
          console.error('debug:', {
            error: String(result.error), status: result.status, signal: result.signal,
            stdout: (result.stdout ?? '').length, stderr: (result.stderr ?? '').slice(0, 200),
          });
        }
        console.error(`FAIL ${caseDef.path} @${caseDef.width}: chrome did not return results`);
        failed += 1;
        continue;
      }
      let parsed;
      try {
        parsed = JSON.parse(pre[1].replace(/&quot;/g, '"').replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>'));
      } catch {
        console.error(`FAIL ${caseDef.path} @${caseDef.width}: unparseable result ${pre[1].slice(0, 120)}`);
        failed += 1;
        continue;
      }
      if (parsed.failures.length > 0) {
        for (const failure of parsed.failures) {
          console.error(`FAIL ${caseDef.path} @${caseDef.width}: ${failure}`);
        }
        failed += parsed.failures.length;
      } else {
        console.log(`ok ${caseDef.path} @${caseDef.width} (${caseDef.checks.join(', ')})`);
      }
    }
  } finally {
    server.close();
  }

  if (failed > 0) {
    console.error(`layout_check_failed failures=${failed}`);
    process.exit(1);
  }
  console.log(`layout_check_ok=true cases=${CASES.length}`);
}

main();
