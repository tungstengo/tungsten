import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

import { test as base, expect, type Page } from '@playwright/test';

// What every browser test of the panel shares: accounts, signing in, a
// watch on the console and, with E2E_COVERAGE=1, a record of the code run.

// The demo seeder's local test accounts, which are demo accounts of the
// panel, and the owner's, which is not: what the demo accounts may not do,
// and those they make, is tested with it. The seeder does not make it, as
// the public demo would then have an admin with a password anyone can read;
// whoever starts the demo for the tests does:
//
//   go run . admin:make-user --name Olive --email owner@example.com --password password
export const accounts = {
    owner: 'owner@example.com',
    admin: 'admin@example.com',
    editor: 'editor@example.com',
    viewer: 'viewer@example.com',
};

export const coverageDir = join(import.meta.dirname, '..', 'test-results-coverage');

interface Fixtures {
    // problems is what the console reported; a test that causes one on
    // purpose takes it out again.
    problems: string[];
    coverage: void;
}

export const test = base.extend<Fixtures>({
    // The tests go through the panel faster than a person, and would run
    // into its limits per user and address: each comes from an address of
    // its own, where the demo trusts the proxy it names (TRUST_PROXY=true).
    extraHTTPHeaders: async ({}, use) => {
        const part = () => 1 + Math.floor(Math.random() * 250);
        await use({ 'X-Forwarded-For': `10.${part()}.${part()}.${part()}` });
    },
    // Every test watches the console: a CSP violation or an uncaught error
    // fails it, so the strict policy cannot quietly break a screen.
    problems: [
        async ({ page }, use) => {
            const problems: string[] = [];
            page.on('console', (m) => {
                // A refused request (422, 403) is logged by the browser too; the
                // tests expect those and check what the page shows instead.
                if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text());
            });
            page.on('pageerror', (e) => problems.push(e.message));
            await use(problems);
            expect(problems).toEqual([]);
        },
        { auto: true },
    ],
    coverage: [
        async ({ page }, use, info) => {
            if (!process.env.E2E_COVERAGE) return use();
            const ran: unknown[] = [];
            const start = () => page.coverage.startJSCoverage({ resetOnNavigation: false });
            const stop = async () => {
                for (const e of await page.coverage.stopJSCoverage()) if (new URL(e.url).pathname.endsWith('/app.js')) ran.push(e.functions);
            };
            // The browser forgets a page's record once it has left the page,
            // so each is written down before the test goes on to the next.
            const { goto, reload } = page;
            page.goto = async (...args) => {
                await stop();
                await start();
                return goto.apply(page, args);
            };
            page.reload = async (...args) => {
                await stop();
                await start();
                return reload.apply(page, args);
            };
            await start();
            await use();
            await stop();
            mkdirSync(coverageDir, { recursive: true });
            writeFileSync(join(coverageDir, `${info.testId}.json`), JSON.stringify(ran));
        },
        { auto: true },
    ],
});

export { expect, type Page };

export async function signIn(page: Page, email: string) {
    // Off the page first: an answer still on its way to it would bring the
    // old session's cookie back, and the sign-in page would lead past itself.
    await page.goto('about:blank');
    await page.context().clearCookies();
    await page.goto('login');
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Password', { exact: true }).fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    // Checking a bcrypt password takes about a second on a slow machine,
    // more while it is busy.
    await expect(page.getByRole('navigation', { name: 'Menu' })).toBeVisible({ timeout: 20_000 });
}

export const rows = (page: Page) => page.locator('main table tbody tr:has(a)');

// toast is the line at the foot of the page that says what was done.
export const toast = (page: Page, text: string | RegExp) => expect(page.locator('[aria-live=polite]')).toContainText(text);

export const unique = (name: string) => `${name} ${Date.now().toString(36)}`;

// pick chooses an option of a field that looks its options up.
export async function pick(page: Page, label: string, option: string) {
    await page.getByRole('button', { name: label }).click();
    await page.locator('input[placeholder="Type to search…"]:focus').fill(option);
    await page.getByRole('option', { name: option, exact: true }).click();
}

// newCompany makes a company of the test's own, so that no test depends on
// what another did to a seeded one, and returns its address.
export async function newCompany(page: Page, name: string): Promise<string> {
    await page.goto('r/companies/create');
    await page.locator('#field-name').fill(name);
    await pick(page, 'Category', 'Café');
    await page.getByRole('tab', { name: 'Contact and media' }).click();
    await page.locator('#field-phone').fill('+44 20 555 0199');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    return page.url();
}

// newUser makes an account of the test's own, with the password "password",
// and returns its email. It signs the browser in as the owner: an account
// that a demo account makes is a demo account too, which keeps its password.
export async function newUser(page: Page): Promise<string> {
    const name = unique('Person');
    const email = `${name.toLowerCase().replace(' ', '.')}@example.com`;
    await signIn(page, accounts.owner);
    await page.goto('r/users/create');
    await page.locator('#field-name').fill(name);
    await page.locator('#field-email').fill(email);
    await page.locator('#field-password').fill('password');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByText('Viewer', { exact: true }).click();
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    return email;
}
