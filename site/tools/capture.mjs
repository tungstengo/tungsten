// Takes the landing page's screenshots from the running demo app: a headless
// Edge or Chrome over the DevTools protocol, signed in with the demo seeder's
// local admin account, writes PNGs to site/tools/out and, when ffmpeg is on
// PATH, WebP copies to site/static/img.
//
//   scripts/admin-demo.ps1          # in another terminal: the demo on :8000
//   node site/tools/capture.mjs
//
// Needs Node 22+ (built-in WebSocket). Nothing outside site/ is written.

import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const base = process.env.ADMIN_URL ?? 'http://127.0.0.1:8000/admin';
const raw = join(site, 'tools', 'out');
const img = join(site, 'static', 'img');
mkdirSync(raw, { recursive: true });
mkdirSync(img, { recursive: true });

const browsers = [
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
];
const exe = process.env.BROWSER ?? browsers.find(existsSync);
if (!exe) throw new Error('no Chrome or Edge found; set BROWSER');

const profile = mkdtempSync(join(tmpdir(), 'site-shots-'));
const port = 9334;
const browser = spawn(exe, [
    '--headless=new', `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
    '--hide-scrollbars', '--no-first-run', '--lang=en-US', 'about:blank',
], { stdio: 'ignore' });

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let page;
for (let i = 0; i < 50 && !page; i++) {
    await sleep(200);
    try {
        const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
        page = targets.find((t) => t.type === 'page');
    } catch { /* not up yet */ }
}
if (!page) throw new Error('the browser did not start');

const ws = new WebSocket(page.webSocketDebuggerUrl);
await new Promise((r) => ws.addEventListener('open', r, { once: true }));
let nextId = 0;
const waiting = new Map();
ws.addEventListener('message', (e) => {
    const msg = JSON.parse(e.data);
    if (msg.id && waiting.has(msg.id)) {
        const { resolve, reject } = waiting.get(msg.id);
        waiting.delete(msg.id);
        msg.error ? reject(new Error(msg.error.message)) : resolve(msg.result);
    }
});
const send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++nextId;
    waiting.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
});
const run = async (expression) => (await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })).result.value;
const go = async (url, settle = 2200) => { await send('Page.navigate', { url }); await sleep(settle); };
const size = (width, height, mobile = false) =>
    send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 2, mobile });
// The Appearance page keeps light or dark in admin:mode and the theme's
// name in admin:theme; the shots use the default theme.
const theme = (t) => run(`localStorage.setItem('admin:mode', '${t}'); localStorage.removeItem('admin:theme'); document.cookie = 'admin_locale=en; path=/admin'`);
// ONLY=plugins takes only the official plugins' shots, ONLY=list only the
// company list's. ONLY=mcp takes the AI access page's: a demo account cannot
// make a key, so name another with ADMIN_EMAIL, and start the demo with
// TRUST_PROXY=true, for the address in the picture.
const only = process.env.ONLY ?? '';

const shots = [];
const shot = async (name) => {
    const { data } = await send('Page.captureScreenshot', { format: 'png' });
    const file = join(raw, `${name}.png`);
    writeFileSync(file, Buffer.from(data, 'base64'));
    shots.push(name);
    console.log('captured', name);
};

try {
    await send('Page.enable');
    await size(1280, 800);
    await go(`${base}/login`, 1500);
    await run(`(() => {
        const set = (sel, v) => { const el = document.querySelector(sel); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, v); el.dispatchEvent(new Event('input', { bubbles: true })); };
        set('input[type=email]', '${process.env.ADMIN_EMAIL ?? 'admin@example.com'}');
        set('input[type=password]', 'password');
        document.querySelector('form').requestSubmit();
    })()`);
    await sleep(2500);

    if (only === 'mcp') {
        // The address under the key is that of an app on the internet.
        await send('Network.enable');
        await send('Network.setExtraHTTPHeaders', { headers: { 'X-Forwarded-Proto': 'https', 'X-Forwarded-Host': 'app.example.com' } });
        for (const t of ['light', 'dark']) {
            await theme(t);
            await go(`${base}/r/ai-access`);
            await run(`[...document.querySelectorAll('button')].find((b) => b.textContent.trim() === 'New key').click()`);
            await sleep(700);
            await run(`(() => {
                const password = document.querySelector('input[type=password]');
                const form = password.closest('form') ?? password.closest('dialog, [role=dialog]');
                const set = (el, v) => { Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, v); el.dispatchEvent(new Event('input', { bubbles: true })); };
                set(form.querySelector('input:not([type=password])'), '${t === 'light' ? 'Claude on my laptop' : 'Claude Code'}');
                set(password, 'password');
                [...document.querySelectorAll('button')].findLast((b) => b.textContent.trim() === 'New key').click();
            })()`);
            await sleep(1800);
            await shot(`plugin-mcp-${t}`);
        }
        throw new Error('done');
    }

    if (only === 'plugins') {
        // Run `go run . schedule:run` in demo-app first, so the health page's
        // scheduler check passes.
        const csrf = `document.querySelector('meta[name=csrf-token]').content`;
        for (const t of ['light', 'dark']) {
            await theme(t);
            await go(`${base}/p/queue`);
            await shot(`plugin-queue-${t}`);
            await go(`${base}/p/health`);
            await shot(`plugin-health-${t}`);
            await go(`${base}/r/logs`);
            await shot(`plugin-logs-${t}`);
            await go(`${base}/p/backups`);
            await shot(`plugin-backups-${t}`);
            // Sign in as the editor, show the banner, come back.
            await go(base);
            await run(`(async () => {
                const users = await (await fetch('${base}/api/r/users?search=editor', { headers: { Accept: 'application/json' } })).json();
                const id = users.data.find((u) => u.email === 'editor@example.com').id;
                await fetch('${base}/api/r/users/actions/impersonate', { method: 'POST', headers: { Accept: 'application/json', 'Content-Type': 'application/json', 'X-CSRF-TOKEN': ${csrf} }, body: JSON.stringify({ ids: [id] }) });
            })()`);
            await go(base);
            await shot(`plugin-impersonate-${t}`);
            await run(`fetch('/impersonate/stop', { method: 'POST', headers: { Accept: 'application/json', 'X-CSRF-TOKEN': ${csrf} } })`);
            await sleep(800);
        }
        throw new Error('done');
    }

    for (const t of ['light', 'dark']) {
        await theme(t);
        // Sorted so that most of the first rows have a logo: some companies
        // have none on purpose, and a screen of empty boxes looks broken.
        await go(`${base}/r/companies?tab=delivery&sort=created_at`);
        await shot(`list-${t}`);
        if (only === 'list') continue;
        await go(base);
        await shot(`dashboard-${t}`);
        await go(`${base}/r/companies/315/edit`);
        await shot(`form-${t}`);
        await go(`${base}/r/companies/315`);
        await shot(`detail-${t}`);
        await go(`${base}/roles`);
        await shot(`roles-${t}`);
    }
    if (only === 'list') throw new Error('done');
    await theme('light');
    await go(`${base}/r/companies/315/edit`);
    await run(`document.querySelector('#field-photos, #field-hours')?.scrollIntoView({ block: 'center' })`);
    await sleep(600);
    await shot('form-media-light');

    await size(390, 844, true);
    for (const t of ['light', 'dark']) {
        await theme(t);
        await go(`${base}/r/companies`);
        await shot(`phone-list-${t}`);
    }
} catch (e) {
    if (e.message !== 'done') throw e;
} finally {
    ws.close();
    browser.kill();
}
await sleep(1500);
try { rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 }); } catch { /* Windows may hold a file; it is a temp folder */ }

for (const name of shots) {
    const phone = name.startsWith('phone');
    const ff = spawnSync('ffmpeg', [
        '-y', '-loglevel', 'error', '-i', join(raw, `${name}.png`),
        '-vf', `scale=${phone ? 780 : 1600}:-1:flags=lanczos`, '-quality', '82', join(img, `${name}.webp`),
    ], { stdio: 'inherit' });
    if (ff.status !== 0) { console.error('ffmpeg failed or missing; PNGs are in', raw); break; }
}
console.log(`${shots.length} screenshots`);
