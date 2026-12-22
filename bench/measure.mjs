// Measures one admin panel in a real headless Edge or Chrome over the
// DevTools protocol, the way a user feels it: from the action to the
// result on screen. Every scenario runs RUNS times after a warm-up; the
// script prints the median and the 90th percentile in milliseconds.
//
//   node bench/measure.mjs go        # our panel   (BENCH_GO, default http://127.0.0.1:8001/admin)
//   node bench/measure.mjs filament  # Filament 5  (BENCH_FILAMENT, default http://127.0.0.1:8002/admin)
//   node bench/measure.mjs octane    # Filament 5 on Octane (BENCH_OCTANE, default http://127.0.0.1:8003/admin)
//
// Results go to BENCH_OUT (default bench/data) as <target>.json, with the
// signed-in session's cookies in <target>-cookies.txt for bench/load.js.
//
// Both sign in with the demo seeder's admin (admin@example.com / password,
// a local test account) and read bench/data/*.sqlite (bench/make-db.py).

import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const RUNS = Number(process.env.RUNS ?? 15);
const which = process.argv[2];
const targets = {
    go: {
        base: process.env.BENCH_GO ?? 'http://127.0.0.1:8001/admin',
        list: '/r/companies',
        edit: '/r/companies/1/edit',
        email: '#login-email',
        password: '#login-password',
        rows: 'main table tbody tr',
        search: 'main input[type=search]',
        sortHeader: 'main thead button[aria-label^="Sort by Company"]',
        editReady: 'input#field-name',
    },
    filament: {
        base: process.env.BENCH_FILAMENT ?? 'http://127.0.0.1:8002/admin',
        list: '/companies',
        edit: '/companies/1/edit',
        email: 'input[type=email]',
        password: 'input[type=password]',
        rows: 'table.fi-ta-table tbody tr.fi-ta-row.fi-clickable',
        search: 'input[type=search]',
        sortHeader: '.fi-ta-header-cell-sort-btn',
        editReady: 'input[id$="name"]',
    },
};
targets.octane = { ...targets.filament, base: process.env.BENCH_OCTANE ?? 'http://127.0.0.1:8003/admin' };
const out = process.env.BENCH_OUT ?? join(import.meta.dirname, 'data');
const target = targets[which];
if (!target) throw new Error('usage: node bench/measure.mjs go|filament|octane');

const browsers = [
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
];
const exe = process.env.BROWSER ?? browsers.find(existsSync);
const profile = mkdtempSync(join(tmpdir(), 'admin-bench-'));
const port = 9300 + Math.floor(Math.random() * 500);
const browser = spawn(exe, [...(process.platform === 'linux' ? ['--no-sandbox'] : []), '--headless=new', `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`, '--window-size=1440,900', '--no-first-run', 'about:blank'], { stdio: 'ignore' });
// The browser goes with the script, also when a step fails or times out.
const closeBrowser = () => {
    try {
        // Edge and Chrome start child processes; on Windows only taskkill
        // /T ends the whole tree.
        if (process.platform === 'win32') {
            // Some of Edge's processes leave the tree; they all carry the
            // throwaway profile's path, so end every one that does.
            const folder = profile.replace(/'/g, "''");
            spawnSync('powershell', ['-NoProfile', '-Command', `Get-CimInstance Win32_Process -Filter "Name='msedge.exe' OR Name='chrome.exe'" | Where-Object { $_.CommandLine -like '*${folder}*' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`], { stdio: 'ignore' });
        }
        else browser.kill();
    } catch {
        // already gone
    }
};
process.on('exit', closeBrowser);
process.on('uncaughtException', (e) => {
    console.error(e);
    process.exit(1);
});
process.on('unhandledRejection', (e) => {
    console.error(e);
    process.exit(1);
});

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let ws;
// A busy machine may take a while to start the browser.
for (let i = 0; i < 150 && !ws; i++) {
    try {
        const pages = await (await fetch(`http://127.0.0.1:${port}/json`)).json();
        const page = pages.find((p) => p.type === 'page');
        if (page) ws = new WebSocket(page.webSocketDebuggerUrl);
    } catch {
        // not listening yet
    }
    if (!ws) await sleep(200);
}
if (!ws) throw new Error(`the browser (${exe}) did not open its debugging port in 30 s`);
await new Promise((r) => ws.addEventListener('open', r));
let id = 0;
const pending = new Map();
const listeners = [];
ws.addEventListener('message', (e) => {
    const msg = JSON.parse(e.data);
    if (msg.id && pending.has(msg.id)) {
        pending.get(msg.id)(msg);
        pending.delete(msg.id);
    } else if (msg.method) listeners.forEach((l) => l(msg));
});
const send = (method, params = {}) =>
    new Promise((resolve, reject) => {
        const n = ++id;
        pending.set(n, (m) => (m.error ? reject(new Error(`${method}: ${m.error.message}`)) : resolve(m.result)));
        ws.send(JSON.stringify({ id: n, method, params }));
    });
const evaluate = async (expression) => {
    const res = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (res.exceptionDetails) throw new Error(res.exceptionDetails.exception?.description ?? res.exceptionDetails.text);
    return res.result.value;
};
// waitFor resolves when expression is true in the page, checked every
// frame; a navigation in between starts the check again in the new page.
const waitFor = async (expression, timeout = 20000) => {
    const until = Date.now() + timeout;
    for (;;) {
        try {
            return await waitOnce(expression, Math.max(100, until - Date.now()));
        } catch (e) {
            if (!/navigated|context|destroyed|Cannot find/i.test(e.message) || Date.now() > until) throw e;
            await sleep(30);
        }
    }
};
const waitOnce = (expression, timeout) =>
    evaluate(`new Promise((resolve, reject) => {
        const until = performance.now() + ${timeout};
        const tick = () => { try { if (${expression}) return resolve(true); } catch {} if (performance.now() > until) return reject(new Error('timeout: ' + ${JSON.stringify(expression)})); requestAnimationFrame(tick); };
        tick();
    })`);
const load = async (url) => {
    await send('Page.navigate', { url });
    await waitFor(`document.readyState !== 'loading'`);
};
await send('Page.enable');
await send('Runtime.enable');
await send('Network.enable');

// Sign in.
await load(target.base + '/login');
await waitFor(`document.querySelector(${JSON.stringify(target.password)})`);
// typeInto sets an input's value the way typing does: React and Livewire
// both listen for the input event.
const typeInto = (sel, value) =>
    evaluate(`(() => {
        const el = document.querySelector(${JSON.stringify(sel)});
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, ${JSON.stringify(value)});
        el.dispatchEvent(new Event('input', { bubbles: true }));
        return true;
    })()`);
await typeInto(target.email, 'admin@example.com');
await typeInto(target.password, 'password');
await evaluate(`document.querySelector(${JSON.stringify(target.password)}).form.requestSubmit()`);
for (let i = 0; ; i++) {
    const href = await evaluate('location.href').catch(() => '');
    if (href && !href.includes('/login')) break;
    if (i > 300) throw new Error('sign-in did not finish: ' + href + '\n' + (await evaluate('document.body.innerText').catch(() => '')).slice(0, 800));
    await sleep(100);
}
console.log('signed in:', await evaluate('location.href'));
mkdirSync(out, { recursive: true });
{
    // The session for the load test: every cookie the browser holds for the panel.
    const { cookies } = await send('Network.getCookies', { urls: [target.base] });
    writeFileSync(join(out, `${which}-cookies.txt`), cookies.map((c) => `${c.name}=${c.value}`).join('; '));
}

const rows = `document.querySelectorAll(${JSON.stringify(target.rows)})`;
const firstRow = `(${rows}[0]?.innerText ?? '')`;
const median = (xs) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)];
const p90 = (xs) => [...xs].sort((a, b) => a - b)[Math.min(xs.length - 1, Math.floor(xs.length * 0.9))];
const results = {};
async function scenario(name, prepare, act) {
    const times = [];
    for (let i = 0; i <= RUNS; i++) {
        await prepare();
        const start = performance.now();
        await act();
        if (i > 0) times.push(performance.now() - start); // the first run warms caches
    }
    results[name] = { median: Math.round(median(times)), p90: Math.round(p90(times)) };
    console.log(`${name.padEnd(34)} median ${String(results[name].median).padStart(5)} ms   p90 ${String(results[name].p90).padStart(5)} ms`);
}

// 1. Open the list: from navigation to 25 rows on screen.
await scenario('Open list (warm cache)', async () => load('about:blank'), async () => {
    await send('Page.navigate', { url: target.base + target.list });
    await waitFor(`${rows}.length >= 10`);
});

// 2. Search: from the last keystroke to rows that all match.
const term = 'Oak Dental';
await scenario('Search "Oak Dental"', async () => {
    await load(target.base + target.list);
    await waitFor(`${rows}.length >= 10`);
}, async () => {
    await typeInto(target.search, term);
    await waitFor(`${rows}.length > 0 && [...${rows}].every((r) => r.innerText.includes(${JSON.stringify(term)}))`);
});

// 3. Sort by name: from the click to a reordered first row.
await scenario('Sort by name', async () => {
    await load(target.base + target.list);
    await waitFor(`${rows}.length >= 10`);
    await evaluate(`window.__before = ${firstRow}`);
}, async () => {
    await evaluate(`document.querySelector(${JSON.stringify(target.sortHeader)}).click()`);
    await waitFor(`${firstRow} !== window.__before`);
});

// 4. Open the edit form: from navigation to the filled name input.
await scenario('Open edit form', async () => load('about:blank'), async () => {
    await send('Page.navigate', { url: target.base + target.edit });
    await waitFor(`document.querySelector(${JSON.stringify(target.editReady)})?.value`);
});

// 5. Bytes for a first visit to the list with an empty cache.
await send('Network.setCacheDisabled', { cacheDisabled: true });
await load('about:blank');
let bytes = 0;
let requests = 0;
listeners.push((m) => {
    if (m.method === 'Network.loadingFinished') {
        bytes += m.params.encodedDataLength;
        requests++;
    }
});
const coldStart = performance.now();
await send('Page.navigate', { url: target.base + target.list });
await waitFor(`${rows}.length >= 10`);
const cold = Math.round(performance.now() - coldStart);
await sleep(1500);
results.cold = { ms: cold, kb: Math.round(bytes / 1024), requests };
console.log(`${'First visit, empty cache'.padEnd(34)} ${cold} ms, ${results.cold.kb} KB in ${requests} requests`);

// 6. What the list, the form and a save ask the server for besides static
// files: load.js has to make the same requests, no fewer.
await send('Network.setCacheDisabled', { cacheDisabled: false });
let asked = [];
listeners.push((m) => {
    if (m.method !== 'Network.requestWillBeSent' || !['Document', 'XHR', 'Fetch', 'Ping'].includes(m.params.type)) return;
    const url = new URL(m.params.request.url);
    if (url.protocol.startsWith('http')) asked.push(`${m.params.request.method} ${url.pathname}${url.search}`);
});
results.requests = {};
for (const [page, path, ready] of [['list', target.list, `${rows}.length >= 10`], ['edit', target.edit, `document.querySelector(${JSON.stringify(target.editReady)})?.value`]]) {
    await load('about:blank');
    asked = [];
    await send('Page.navigate', { url: target.base + path });
    await waitFor(ready);
    await sleep(2000);
    results.requests[page] = [...asked];
    console.log(`${`Requests of the ${page}`.padEnd(34)} ${asked.join(', ')}`);
}
// The form is still open: save it with a changed name.
asked = [];
const saved = `${await evaluate(`document.querySelector(${JSON.stringify(target.editReady)}).value`)} saved`;
await typeInto(target.editReady, saved);
await sleep(300);
await evaluate(`document.querySelector(${JSON.stringify(target.editReady)}).form.requestSubmit()`);
await sleep(3000);
results.requests.save = [...asked];
console.log(`${'Requests of a save'.padEnd(34)} ${asked.join(', ')}`);
await load(target.base + target.edit);
await waitFor(`document.querySelector(${JSON.stringify(target.editReady)})?.value === ${JSON.stringify(saved)}`);

writeFileSync(join(out, `${which}.json`), JSON.stringify(results, null, 2));
ws.close();
closeBrowser();
await sleep(500);
try {
    rmSync(profile, { recursive: true, force: true });
} catch {
    // The browser may still hold the profile for a moment.
}
