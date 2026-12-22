// Records the README's admin panel GIF: drives a headless Edge or Chrome
// over the DevTools protocol through the demo (scripts/admin-demo.ps1 must
// be running on http://127.0.0.1:8000), saves frames, and joins them with
// ffmpeg into admin/docs/demo.gif.
//
//   node scripts/admin-gif.mjs
//
// It uses a throwaway browser profile and signs in with the demo seeder's
// admin account. Needs Node 22+ (built-in WebSocket) and ffmpeg on PATH.

import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const base = process.env.ADMIN_URL ?? 'http://127.0.0.1:8000/admin';
const out = join(root, 'admin', 'docs', 'demo.gif');
const fps = 10;
const [width, height] = [1280, 800];

const browsers = [
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
];
const exe = process.env.BROWSER ?? browsers.find(existsSync);
if (!exe) throw new Error('no Chrome or Edge found; set BROWSER');

const profile = mkdtempSync(join(tmpdir(), 'admin-gif-'));
const frames = join(profile, 'frames');
mkdirSync(frames);
const port = 9333;
const browser = spawn(exe, [
    '--headless=new', `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
    `--window-size=${width},${height}`, '--hide-scrollbars', '--no-first-run', '--lang=en', 'about:blank',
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
const go = async (url, settle = 1500) => {
    await send('Page.navigate', { url });
    await sleep(settle);
};

let frame = 0;
// hold captures the screen once and repeats it for the given seconds.
const hold = async (seconds) => {
    const { data } = await send('Page.captureScreenshot', { format: 'png' });
    const png = Buffer.from(data, 'base64');
    for (let i = 0; i < Math.max(1, Math.round(seconds * fps)); i++) {
        writeFileSync(join(frames, `f${String(frame++).padStart(4, '0')}.png`), png);
    }
};
const type = async (text) => {
    for (const ch of text) {
        await send('Input.insertText', { text: ch });
        await sleep(120);
        await hold(0.2);
    }
};

try {
    await send('Page.enable');
    await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false });

    // Sign in with the seeded demo admin (a local test account)...
    await go(`${base}/login`);
    await run(`(() => {
        const set = (sel, v) => { const el = document.querySelector(sel); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, v); el.dispatchEvent(new Event('input', { bubbles: true })); };
        set('input[type=email]', 'admin@example.com');
        set('input[type=password]', 'password');
        document.querySelector('form').requestSubmit();
    })()`);
    await sleep(2500);
    await run(`localStorage.setItem('admin:mode', 'light'); localStorage.removeItem('admin:theme'); document.cookie = 'admin_locale=en; path=/admin'`);

    await go(base, 2500);
    await hold(1.6);

    await go(`${base}/r/companies`, 2000);
    await hold(1.2);
    await go(`${base}/r/companies?tab=delivery&filter%5Bemployees%5D%5Bmin%5D=10&sort=-employees`, 2000);
    await hold(1.4);

    // Ctrl+K and a search...
    await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'k', code: 'KeyK', windowsVirtualKeyCode: 75, modifiers: 2 });
    await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'k', code: 'KeyK', windowsVirtualKeyCode: 75, modifiers: 2 });
    await sleep(400);
    await type('harbour');
    await sleep(800);
    await hold(1.2);
    await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });

    // A record's form: opening hours and photos...
    await go(`${base}/r/companies/315/edit`, 2000);
    await run(`document.querySelector('#field-photos, #field-hours')?.scrollIntoView({ block: 'center' })`);
    await sleep(600);
    await hold(1.6);

    // An official plugin's page: the system's health...
    await go(`${base}/p/health`, 2500);
    await hold(1.4);

    // …and the panel in the dark.
    await run(`localStorage.setItem('admin:mode', 'dark')`);
    await go(base, 2500);
    await hold(1.4);
    await run(`localStorage.setItem('admin:mode', 'light')`);
} finally {
    ws.close();
    browser.kill();
}

mkdirSync(dirname(out), { recursive: true });
const ff = spawnSync('ffmpeg', [
    '-y', '-loglevel', 'error', '-framerate', String(fps), '-i', join(frames, 'f%04d.png'),
    '-vf', 'scale=960:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=128:stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle',
    out,
], { stdio: 'inherit' });
await sleep(500);
rmSync(profile, { recursive: true, force: true });
if (ff.status !== 0) process.exit(ff.status ?? 1);
console.log(`${frame} frames → ${out}`);
