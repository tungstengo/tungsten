// Screenshots of every theme on the shop example, for the README and the
// theme pack's page: node scripts/theme-shots.mjs while scripts/shop-demo.ps1
// runs. Writes admin/docs/themes/{theme}-{mode}.png and appearance.png.
import { mkdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const require = createRequire(join(root, 'admin/ui/package.json'));
const { chromium } = require('@playwright/test');

const base = process.env.SHOP_URL ?? 'http://127.0.0.1:8010/admin';
const out = join(root, 'admin/docs/themes');
mkdirSync(out, { recursive: true });

const shots = [
    ['classic', 'light', 'r/orders'],
    ['classic', 'dark', 'r/orders'],
    ['slate', 'light', ''],
    ['contrast', 'light', 'r/products'],
];

const browser = await chromium.launch({ channel: process.env.E2E_CHANNEL ?? 'msedge' });
const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1, locale: 'en-US' });
await page.goto(`${base}/login`);
await page.getByLabel('Email').fill('manager@example.com');
await page.getByLabel('Password', { exact: true }).fill('password');
await page.getByRole('button', { name: 'Sign in' }).click();
await page.waitForURL(/\/admin$/);

for (const [theme, mode, at] of shots) {
    await page.evaluate(([t, m]) => {
        localStorage.setItem('admin:theme', t);
        localStorage.setItem('admin:mode', m);
    }, [theme, mode]);
    await page.goto(`${base}/${at}`);
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(400);
    await page.screenshot({ path: join(out, `${theme}-${mode}.png`) });
    console.log(`${theme}-${mode}.png`);
}

await page.evaluate(() => {
    localStorage.removeItem('admin:theme');
    localStorage.removeItem('admin:mode');
});
await page.goto(`${base}/appearance`);
await page.waitForLoadState('networkidle');
await page.waitForTimeout(400);
await page.screenshot({ path: join(out, 'appearance.png'), fullPage: true });
console.log('appearance.png');
await browser.close();
