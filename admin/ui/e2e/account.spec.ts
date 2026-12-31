import { createHmac } from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';

import { accounts, expect, newCompany, newUser, rows, signIn, test, toast, unique, type Page } from './panel';

// Signing in and out, a person's own pages, and what the panel does when
// the session is over. Passwords and two-factor change only on accounts
// the tests make: the demo's own are locked, and other tests use them.

const menu = (page: Page) => page.getByRole('navigation', { name: 'Menu' });
const account = async (page: Page, item: string) => {
    await page.getByRole('button', { name: 'Account' }).first().click();
    await page.getByRole('menuitem', { name: item }).click();
};

// signOut waits for the sign-in page: the page it leaves may have an Email
// field too.
const signOut = async (page: Page) => {
    await account(page, 'Sign out');
    await expect(page.getByRole('heading', { name: 'Sign in to the admin panel' })).toBeVisible();
};

// totp is the code an authenticator app shows now (RFC 6238).
function totp(secret: string, step = 0): string {
    const bits = [...secret.replace(/\s|=/g, '')].map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('');
    const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
    const at = Buffer.alloc(8);
    at.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + step));
    const mac = createHmac('sha1', key).update(at).digest();
    return String((mac.readUInt32BE(mac[19] & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0');
}

// endSession lets the page's own requests finish first: an answer still on
// its way would bring the cookie back.
async function endSession(page: Page) {
    await page.waitForLoadState('networkidle');
    await page.context().clearCookies();
}

test('signing in leads to the page that was asked for, and out means out', async ({ page }) => {
    await page.goto('r/amenities?sort=-name');
    await expect(page).toHaveURL(/login\?next=/);
    await page.getByLabel('Password', { exact: true }).fill('password');
    await page.getByRole('button', { name: 'Show password' }).click();
    await expect(page.getByLabel('Password', { exact: true })).toHaveAttribute('type', 'text');
    await page.getByLabel('Email').fill(accounts.viewer);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(rows(page).first()).toBeVisible({ timeout: 20_000 });
    await expect(page).toHaveURL(/r\/amenities\?sort=-name$/);

    await signOut(page);
    await page.goto('r/companies');
    await expect(page).toHaveURL(/login/);
});

test('a demo account fills the form', async ({ page }) => {
    await page.goto('login');
    await page.getByRole('button', { name: /Viewer: looks only/ }).click();
    await expect(page.getByLabel('Email')).toHaveValue(accounts.viewer);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(menu(page)).toBeVisible({ timeout: 20_000 });
});

test('a session that ended keeps what was typed on the page', async ({ page }) => {
    await signIn(page, accounts.editor);
    await page.goto('r/amenities/create');
    await page.getByLabel('Amenity').fill('Typed before the session ended');
    await endSession(page);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Your session has expired.');
    await expect(page.getByLabel('Amenity')).toHaveValue('Typed before the session ended');
    await expect(page).toHaveURL(/r\/amenities\/create$/);

    await signIn(page, accounts.admin);
    await page.goto('settings');
    await page.locator('#field-site_name').fill('Typed here');
    await endSession(page);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Your session has expired.');
    await expect(page.locator('#field-site_name')).toHaveValue('Typed here');
    // With nothing to lose, the panel goes to the sign-in page.
    await signIn(page, accounts.editor);
    await page.goto('r/amenities');
    await endSession(page);
    await page.getByRole('button', { name: 'Sort by Amenity' }).click();
    await expect(page).toHaveURL(/login\?next=/);
});

test('a long form brings the reason it was not saved into view', async ({ page }) => {
    await signIn(page, accounts.admin);
    const url = await newCompany(page, unique('Long'));
    await page.setViewportSize({ width: 1280, height: 420 });
    await page.goto(`${url}/edit`);
    await page.getByRole('tab', { name: 'Service' }).click();
    await page.getByLabel('Hours 1', { exact: true }).fill('Typed at the foot');
    await endSession(page);
    const save = page.getByRole('button', { name: 'Save', exact: true });
    const reason = page.getByRole('alert');
    await save.click();
    await expect(reason).toContainText('Your session has expired.');
    await expect(reason).toBeInViewport();
    // And again, for someone who tries twice.
    await save.click();
    await expect(reason).toBeInViewport();
    await expect(page.getByLabel('Hours 1', { exact: true })).toHaveValue('Typed at the foot');
});

test('asks before unsaved settings are lost', async ({ page }) => {
    await signIn(page, accounts.admin);
    await page.goto('settings');
    await page.locator('#field-site_name').fill('Not saved');
    page.once('dialog', (d) => d.dismiss());
    await menu(page).getByRole('link', { name: 'Activity' }).click();
    await expect(page.locator('#field-site_name')).toHaveValue('Not saved');
    page.once('dialog', (d) => d.accept());
    await menu(page).getByRole('link', { name: 'Activity' }).click();
    await expect(page.getByRole('heading', { name: 'Activity', level: 1 })).toBeVisible();
});

// late holds the page's saves until go is called.
async function lateSave(page: Page, url: RegExp) {
    let go = () => {};
    const gate = new Promise<void>((resolve) => (go = resolve));
    await page.route(url, async (route) => {
        if (route.request().method() === 'PATCH') await gate;
        await route.continue();
    });
    return go;
}

test('what is typed while the settings are saved is still there, and still to be saved', async ({ page }) => {
    await signIn(page, accounts.admin);
    await page.goto('settings');
    const name = page.locator('#field-site_name');
    const email = page.locator('#field-contact_email');
    const save = page.getByRole('button', { name: 'Save', exact: true });
    const [title, address] = [unique('Site'), `${unique('typed').replace(' ', '.')}@example.com`];
    const go = await lateSave(page, /\/api\/settings$/);
    await name.fill(title);
    await save.click();
    await expect(save).toBeDisabled();
    await email.fill(address);
    go();
    await toast(page, 'Saved.');
    await expect(save).toBeEnabled();
    await expect(email).toHaveValue(address);
    // It counts as not saved, and the next save writes it.
    page.once('dialog', (d) => d.dismiss());
    await menu(page).getByRole('link', { name: 'Activity' }).click();
    await expect(email).toHaveValue(address);
    await save.click();
    await expect(save).toBeEnabled();
    await menu(page).getByRole('link', { name: 'Activity' }).click();
    await expect(page.getByRole('heading', { name: 'Activity', level: 1 })).toBeVisible();
    await page.goto('settings');
    await expect(name).toHaveValue(title);
    await expect(email).toHaveValue(address);
});

test('a changed password leaves its boxes', async ({ page }) => {
    const person = await newUser(page);
    await signIn(page, person);
    await page.goto('profile');
    const fresh = page.locator('#field-password');
    const current = page.locator('#field-current_password');
    await fresh.fill('another-password');
    await current.fill('password');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await toast(page, 'Saved.');
    await expect(fresh).toHaveValue('');
    await expect(current).toHaveCount(0);
    // The next change asks for it anew.
    await fresh.fill('a-third-password');
    await expect(current).toHaveValue('');
});

test('two-factor sign-in: turn on, use a code and a recovery code, turn off', async ({ page }) => {
    test.slow();
    const email = await newUser(page);
    await signIn(page, email);
    await account(page, 'Security');

    await page.getByRole('button', { name: 'Turn on' }).click();
    const password = page.getByLabel('Confirm with your password');
    await password.fill('wrong');
    await page.getByRole('button', { name: 'Continue' }).click();
    await expect(page.getByText('This is not your current password.')).toBeVisible();
    await password.fill('password');
    await page.getByRole('button', { name: 'Continue' }).click();

    await expect(page.getByRole('img', { name: 'QR code for your authenticator app' })).toBeVisible();
    const secret = await page.locator('code').innerText();
    const code = page.getByLabel('Enter the six-digit code the app shows');
    await code.fill('000000');
    await page.getByRole('button', { name: 'Turn on' }).click();
    await expect(page.getByText(/This code is not right/)).toBeVisible();
    await code.fill(totp(secret));
    await page.getByRole('button', { name: 'Turn on' }).click();
    await expect(page.getByText('Save your recovery codes')).toBeVisible();
    const recovery = await page.locator('main ul.font-mono li, ul.font-mono li').allInnerTexts();
    expect(recovery).toHaveLength(8);
    await page.getByRole('button', { name: 'I saved them' }).click();
    await expect(page.getByText(/8 recovery codes left/)).toBeVisible();

    const passwordStep = async () => {
        await signOut(page);
        await page.getByLabel('Email').fill(email);
        await page.getByLabel('Password', { exact: true }).fill('password');
        await page.getByRole('button', { name: 'Sign in' }).click();
        await expect(page.getByRole('heading', { name: 'Enter your code' })).toBeVisible({ timeout: 20_000 });
    };
    // The password alone does not open the panel.
    await passwordStep();
    await page.goto('r/companies');
    await expect(page).toHaveURL(/login/);

    // The next code: the one that turned it on has been used.
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Password', { exact: true }).fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await page.getByLabel('Code', { exact: true }).fill(totp(secret, 1));
    await page.getByRole('button', { name: 'Verify' }).click();
    await expect(menu(page)).toBeVisible();

    await passwordStep();
    const useRecovery = async (c: string) => {
        await page.getByLabel('Recovery code', { exact: true }).fill(c);
        await page.getByRole('button', { name: 'Verify' }).click();
    };
    await page.getByRole('button', { name: 'Use a recovery code' }).click();
    await useRecovery(recovery[0]);
    await expect(menu(page)).toBeVisible();

    // Each recovery code works once.
    await passwordStep();
    await page.getByRole('button', { name: 'Use a recovery code' }).click();
    await useRecovery(recovery[0]);
    await expect(page.getByText(/This code is not right/)).toBeVisible();
    await useRecovery(recovery[1]);
    await expect(menu(page)).toBeVisible();

    await account(page, 'Security');
    await expect(page.getByText(/6 recovery codes left/)).toBeVisible();
    await page.getByRole('button', { name: 'New recovery codes' }).click();
    await password.fill('password');
    await page.getByRole('button', { name: 'Continue' }).click();
    const fresh = await page.locator('ul.font-mono li').allInnerTexts();
    expect(fresh.filter((c) => recovery.includes(c))).toEqual([]);
    await page.getByRole('button', { name: 'I saved them' }).click();

    await page.getByRole('button', { name: 'Turn off' }).click();
    await password.fill('password');
    await page.getByRole('button', { name: 'Turn off' }).click();
    await toast(page, 'Two-factor sign-in is off.');
    await expect(page.getByText('Off. Signing in asks only for your password.')).toBeVisible();
});

test('a new password needs the old one', async ({ page }) => {
    const email = await newUser(page);
    await signIn(page, email);
    await account(page, 'Profile');
    const current = page.getByLabel('Current password');
    await expect(current).toHaveCount(0);
    await page.getByLabel('New password').fill('another long one');
    await current.fill('not it');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText('This is not your current password.')).toBeVisible();
    await current.fill('password');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await toast(page, 'Saved.');

    // This browser stays in; the new password is the one that works.
    await page.reload();
    await expect(menu(page)).toBeVisible();
    await signOut(page);
    for (const [p, ok] of [['password', false], ['another long one', true]] as const) {
        await page.getByLabel('Email').fill(email);
        await page.getByLabel('Password', { exact: true }).fill(p);
        await page.getByRole('button', { name: 'Sign in' }).click();
        await expect(ok ? menu(page) : page.getByText('The email or password is incorrect.')).toBeVisible({ timeout: 20_000 });
    }
});

test('a forgotten password: the same answer for anyone, and a dead link says so', async ({ page }) => {
    await page.goto('login');
    await page.getByRole('link', { name: 'Forgot password?' }).click();
    await page.getByLabel('Email').fill('nobody@example.com');
    await page.getByRole('button', { name: 'Send reset link' }).click();
    await expect(page.getByText(/If nobody@example.com has an account/)).toBeVisible();
    await page.getByRole('link', { name: 'Back to sign in' }).click();
    await expect(page.getByRole('heading', { name: 'Sign in to the admin panel' })).toBeVisible();
});

// The mail itself, its link and what the link then does are tried in Go
// (admin/reset_test.go), as this app has no worker to send it: here the page
// it opens, with the server's own answers but for the two that need the mail.
test('a reset link: the rules of a new password, the way back to sign in, and a link that was used', async ({ page }) => {
    const link = 'reset-password/of-the-mail?email=someone%40example.com';
    const password = page.getByLabel('New password', { exact: true });
    const again = page.getByLabel('Repeat the new password');
    const saved = () => page.getByRole('button', { name: 'Save password' }).click();
    await page.route('**/api/password/check?**', (route) => route.fulfill({ json: { valid: true } }));
    await page.goto(link);
    await expect(page.getByRole('heading', { name: 'Choose a new password' })).toBeVisible();
    await expect(page.getByLabel('Email')).toHaveValue('someone@example.com');
    await password.fill('short');
    await saved();
    await expect(page.getByText('Use at least 8 characters.')).toBeVisible();
    await password.fill('a long one');
    await again.fill('another long one');
    await saved();
    await expect(page.getByText('The two passwords differ.')).toBeVisible();

    // The server knows no such link: someone used it while the page was open.
    await again.fill('a long one');
    await saved();
    await expect(page.getByRole('heading', { name: 'This link no longer works' })).toBeVisible();
    await page.getByRole('link', { name: 'Send reset link' }).click();
    await expect(page.getByLabel('Email')).toBeVisible();

    await page.route('**/api/password/reset', (route) => route.fulfill({ json: { redirect: `${new URL(page.url()).pathname.replace(/reset-password.*/, 'login')}?reset=1` } }));
    await page.goto(link);
    await password.fill('a long one');
    await again.fill('a long one');
    await saved();
    await expect(page.getByRole('status')).toHaveText('Your password was changed. Sign in with the new one.');
    await expect(page.getByRole('heading', { name: 'Sign in to the admin panel' })).toBeVisible();

    // A link that is dead from the start does not ask for a password first.
    await page.unroute('**/api/password/check?**');
    await page.goto(link);
    await expect(page.getByRole('heading', { name: 'This link no longer works' })).toBeVisible();
    await expect(password).toHaveCount(0);
});

test('speaks the language picked, and remembers', async ({ page }) => {
    await signIn(page, accounts.viewer);
    await page.getByRole('button', { name: 'Account' }).first().click();
    await page.getByRole('menuitem', { name: /^Language/ }).click();
    await expect(page.getByRole('menuitemradio', { name: 'English' })).toHaveAttribute('aria-checked', 'true');
    await page.getByRole('menuitemradio', { name: 'Türkçe' }).click();
    await page.goto('r/companies');
    await expect(page.getByRole('button', { name: 'Sütunlar' })).toBeVisible();
    await page.reload();
    await page.getByRole('button', { name: 'Hesap' }).first().click();
    await page.getByRole('menuitem', { name: /^Dil/ }).click();
    await page.getByRole('menuitemradio', { name: 'Deutsch' }).click();
    await expect(page.getByRole('button', { name: 'Spalten' })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('lang', 'de');
    await page.getByRole('button', { name: 'Konto' }).first().click();
    await page.getByRole('menuitem', { name: /^Sprache/ }).click();
    await page.getByRole('menuitemradio', { name: 'English' }).click();
    await expect(page.getByRole('button', { name: 'Columns' })).toBeVisible();
});

// The demo's own labels are in its lang/tr.json and the plugins' in theirs: none may be left in English
// on a page, whichever answer of the server brings it.
test("the app's labels are in the language picked, on every page", async ({ page }) => {
    const files = ['../../demo-app', ...readdirSync('../../plugins').map((name) => `../../plugins/${name}`)];
    const turkish = Object.assign({}, ...files.map((dir) => JSON.parse(readFileSync(`${dir}/lang/tr.json`, 'utf8')))) as Record<string, unknown>;
    const english = Object.keys(turkish).filter((text) => typeof turkish[text] === 'string' && turkish[text] !== text);
    await signIn(page, accounts.admin);
    await page.context().addCookies([{ name: 'admin_locale', value: 'tr', url: new URL(page.url()).origin }]);
    for (const [path, shows] of [
        ['', 'Yeni şirketler'],
        ['r/companies', 'Kategori'],
        ['r/companies/create', 'Şirket adı'],
        ['r/companies/1', 'İletişim ve hizmet'],
        ['r/companies/1/edit', 'Şirket adı'],
        ['p/reports', 'Şehir adını düzelt'],
        ['settings', 'Site adı'],
        ['roles', 'Editör'],
        ['appearance', 'Arduvaz'],
    ]) {
        await page.goto(path);
        await expect(page.getByRole('main').getByText(shows, { exact: true }).first()).toBeVisible();
        const left = await page.evaluate((labels) => {
            const shown = new Set<string>();
            const texts = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
            while (texts.nextNode()) shown.add((texts.currentNode as Text).data.trim());
            return labels.filter((label) => shown.has(label));
        }, english);
        expect(left, `still in English on /${path}`).toEqual([]);
    }
});

// "25.000" is twenty-five thousand in Turkish, and was saved as 25.
test('a number is typed as the language writes it', async ({ page }) => {
    await signIn(page, accounts.admin);
    const km = async (locale: string, typed: string) => {
        await page.context().addCookies([{ name: 'admin_locale', value: locale, url: new URL(page.url()).origin }]);
        await page.goto('r/companies/create');
        await page.getByRole('tab').nth(2).click(); // Service
        await page.locator('#field-delivery').click();
        const input = page.locator('#field-delivery_km');
        await input.fill(typed);
        await input.blur();
        return input;
    };
    // Leaving the input shows what was understood.
    await expect(await km('tr', '25.000')).toHaveValue('25000');
    await expect(await km('tr', '2.5')).toHaveValue('2,5');
    await expect(await km('en', '25,000')).toHaveValue('25000');
    await expect(await km('en', '2,5')).toHaveValue('2.5');
    await expect(await km('en', 'many')).toHaveValue('many');
});

test('reads right to left in Arabic', async ({ page }) => {
    await signIn(page, accounts.viewer);
    // A pick from before the server knew of it moves to the cookie, once.
    await page.evaluate(() => localStorage.setItem('admin:locale', 'ar'));
    await page.goto('r/companies');
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
    expect(await page.evaluate(() => localStorage.getItem('admin:locale'))).toBeNull();
    await expect(page.locator('html')).toHaveAttribute('lang', 'ar');
    // The menu stands on the right, the list on its left.
    const menuBox = await page.locator('aside').first().boundingBox();
    const table = await page.getByRole('table').boundingBox();
    expect(menuBox!.x).toBeGreaterThan(table!.x);
    // A phone number still reads left to right.
    await expect(page.getByRole('cell', { name: /^\+\d/ }).first()).toBeVisible();
    // The server says it from the first byte: nothing turns around on screen.
    const html = await (await page.request.get('r/companies')).text();
    expect(html).toContain('<html lang="ar" dir="rtl"');
});

test('signs in as a user and comes back', async ({ page }) => {
    const email = await newUser(page);
    await page.goto(`r/users?search=${encodeURIComponent(email)}`);
    await rows(page).getByRole('button', { name: 'Row actions' }).click();
    await page.getByRole('menuitem', { name: 'Sign in as' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Sign in as' }).click();
    await expect(page).not.toHaveURL(/admin\/r\/users/);
    await page.goto('r/companies');
    const banner = page.getByRole('status').filter({ hasText: 'You are signed in as' });
    await expect(banner).toBeVisible();
    await expect(menu(page).getByText('Users')).toHaveCount(0);
    await page.getByRole('button', { name: 'Back to my account' }).click();
    await expect(menu(page).getByText('Users')).toBeVisible();
    await expect(banner).toHaveCount(0);
});

// Whoever has no code of the user's goes back from the page that asks for it.
test('comes back from the code step of a user with two-factor on', async ({ page, browser, baseURL }) => {
    test.slow();
    const email = await newUser(page);
    const phone = await browser.newContext({ baseURL, locale: 'en-US' });
    const theirs = await phone.newPage();
    await signIn(theirs, email);
    await account(theirs, 'Security');
    await theirs.getByRole('button', { name: 'Turn on' }).click();
    await theirs.getByLabel('Confirm with your password').fill('password');
    await theirs.getByRole('button', { name: 'Continue' }).click();
    const secret = await theirs.locator('code').innerText();
    await theirs.getByLabel('Enter the six-digit code the app shows').fill(totp(secret));
    await theirs.getByRole('button', { name: 'Turn on' }).click();
    await expect(theirs.getByText('Save your recovery codes')).toBeVisible();
    await phone.close();

    await page.goto(`r/users?search=${encodeURIComponent(email)}`);
    await rows(page).getByRole('button', { name: 'Row actions' }).click();
    await page.getByRole('menuitem', { name: 'Sign in as' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Sign in as' }).click();
    await expect(page.getByRole('heading', { name: 'Enter your code' })).toBeVisible({ timeout: 20_000 });
    await expect(page.getByRole('status').filter({ hasText: 'You are signed in as' })).toBeVisible();
    await page.getByRole('button', { name: 'Back to my account' }).click();
    await expect(menu(page).getByText('Users')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Back to my account' })).toHaveCount(0);
});

// Every answer writes the session cookie. One that was under way when the
// session got its new ID must not write the old one back.
test('becomes a user and comes back while the page is still loading', async ({ page }) => {
    // late keeps the answers to the reads asked before the write at url is
    // answered until a moment later, and the next page until they arrived.
    const late = async (url: string) => {
        const waiting: Promise<unknown>[] = [];
        let over = false;
        const written = page.waitForResponse((res) => res.url().endsWith(url)).then(() => {
            over = true;
            return page.waitForTimeout(300);
        });
        await page.unrouteAll();
        await page.route('**/api/**', async (route) => {
            if (over || route.request().method() !== 'GET') return route.continue();
            const res = await route.fetch();
            const arrived = written.then(() => route.fulfill({ response: res })).catch(() => {}); // or nobody waits for it any more
            waiting.push(arrived);
            await arrived;
        });
        await page.route('**/admin', async (route) => {
            await written;
            await Promise.all(waiting);
            await route.continue();
        });
        return () => expect.poll(() => waiting.length).toBeGreaterThan(0);
    };

    const email = await newUser(page);
    await page.waitForLoadState('networkidle');
    let loading = await late('/actions/impersonate');
    await page.goto(`r/users?search=${encodeURIComponent(email)}`);
    await rows(page).getByRole('button', { name: 'Row actions' }).click();
    await page.getByRole('menuitem', { name: 'Sign in as' }).click();
    await loading();
    await page.getByRole('dialog').getByRole('button', { name: 'Sign in as' }).click();
    const back = page.getByRole('button', { name: 'Back to my account' });
    await expect(back).toBeVisible();
    await page.reload();
    await expect(back).toBeVisible();
    await page.waitForLoadState('networkidle');

    loading = await late('/impersonate/stop');
    await page.goto('r/companies');
    await loading();
    await back.click();
    await expect(menu(page).getByText('Users')).toBeVisible();
    await page.reload();
    await expect(menu(page).getByText('Users')).toBeVisible();
    await expect(back).toHaveCount(0);
});

test('on a phone the menu is a picker', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await page.goto('login');
    await page.getByLabel('Email').fill(accounts.admin);
    await page.getByLabel('Password', { exact: true }).fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    const picker = page.locator('#mobile-menu');
    await expect(picker).toBeVisible({ timeout: 20_000 });
    await picker.selectOption({ label: 'Companies' });
    await expect(page).toHaveURL(/r\/companies$/);
    await expect(rows(page).first()).toBeVisible();
    // The page itself never scrolls sideways; the table does, in its box.
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    // The search box gets the width, and every tool above the table fits on screen.
    expect((await page.getByRole('searchbox', { name: 'Search' }).boundingBox())!.width).toBeGreaterThan(300);
    const right = await page.getByRole('link', { name: /Excel/ }).evaluate((el) => el.getBoundingClientRect().right);
    expect(right).toBeLessThanOrEqual(390);
    // Ctrl+K's search, from a button, as a phone has no keys to press it.
    await page.getByRole('button', { name: 'Search' }).click();
    await expect(page.getByRole('dialog').getByRole('combobox')).toBeVisible();
    await page.keyboard.press('Escape');
    await picker.selectOption({ label: 'Reports' });
    await expect(page.getByRole('heading', { name: 'Reports', level: 1 })).toBeVisible();
});

test('a demo says which version it runs', async ({ page }) => {
    // The linker writes the version into a demo image; here the page gets one.
    await page.route(/\/admin(\/login)?$/, async (route) => {
        const res = await route.fetch();
        await route.fulfill({ response: res, body: (await res.text()).replace('<div id="admin"', '<div id="admin" data-version="v9.9.9"') });
    });
    await page.goto('login');
    const version = page.getByText('Tungsten v9.9.9');
    await expect(version).toBeVisible();
    await page.getByRole('button', { name: /Admin: every right/ }).click();
    await page.getByRole('button', { name: 'Sign in' }).click();
    await page.getByRole('button', { name: 'Account' }).click();
    await expect(page.getByRole('menuitem', { name: 'Tungsten v9.9.9' })).toHaveAttribute('href', 'https://tungstengo.com/changelog/');
});

// The button turned, stopped, and nothing said why.
test('a sign-in that did not reach the server says so', async ({ page, problems }) => {
    await page.goto('login');
    await page.getByLabel('Email').fill(accounts.admin);
    await page.getByLabel('Password', { exact: true }).fill('password');
    await page.route('**/api/login', (route) => route.abort());
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByRole('alert')).not.toBeEmpty();
    // The browser logs the failure this test made.
    problems.splice(0, problems.length, ...problems.filter((p) => !p.includes('ERR_FAILED')));
});

test('a two-factor setup that was finished elsewhere says so', async ({ page }) => {
    await signIn(page, await newUser(page));
    await account(page, 'Security');
    await page.getByRole('button', { name: 'Turn on' }).click();
    await page.getByLabel('Confirm with your password').fill('password');
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.route('**/api/two-factor/confirm', (route) => route.fulfill({ status: 409, json: { message: 'Start again.' } }));
    await page.getByLabel('Enter the six-digit code the app shows').fill('123456');
    await page.getByRole('button', { name: 'Turn on' }).click();
    await expect(page.getByRole('alert')).toHaveText('Start again.');
});
