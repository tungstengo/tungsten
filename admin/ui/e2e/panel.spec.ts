import { expect, test, type Page } from '@playwright/test';

// The demo seeder's local test accounts.
const accounts = {
    admin: 'admin@example.com',
    viewer: 'viewer@example.com',
};

async function signIn(page: Page, email: string) {
    await page.goto('login');
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('Password', { exact: true }).fill('password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    // Checking a bcrypt password takes about a second on a slow machine,
    // more while it is busy.
    await expect(page.getByRole('navigation', { name: 'Menu' })).toBeVisible({ timeout: 20_000 });
}

// Every test watches the console: a CSP violation or an uncaught error
// fails it, so the strict policy cannot quietly break a screen.
test.beforeEach(async ({ page }) => {
    const problems: string[] = [];
    page.on('console', (m) => {
        // A refused request (422, 403) is logged by the browser too; the
        // tests expect those and check what the page shows instead.
        if (m.type() === 'error' && !/status of 4\d\d/.test(m.text())) problems.push(m.text());
    });
    page.on('pageerror', (e) => problems.push(e.message));
    (page as Page & { problems: string[] }).problems = problems;
});
test.afterEach(async ({ page }) => {
    expect((page as Page & { problems: string[] }).problems).toEqual([]);
});

test('signs in and shows the dashboard', async ({ page }) => {
    await signIn(page, accounts.admin);
    await expect(page.getByRole('heading', { name: 'Overview' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Companies by city' })).toBeVisible();
});

test('a wrong password is refused', async ({ page }) => {
    await page.goto('login');
    await page.getByLabel('Email').fill(accounts.admin);
    await page.getByLabel('Password', { exact: true }).fill('wrong-password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.getByText('The email or password is incorrect.')).toBeVisible();
});

test('searches and sorts the list', async ({ page }) => {
    await signIn(page, accounts.admin);
    await page.goto('r/companies');
    const rows = page.locator('main table tbody tr:has(a)');
    await expect(rows).toHaveCount(25);

    await page.getByPlaceholder('Search…').fill('Harbour');
    // The old rows stay until the answer arrives; wait until every row matches.
    await expect(page).toHaveURL(/search=Harbour/);
    await expect.poll(async () => (await rows.allInnerTexts()).every((text) => text.includes('Harbour'))).toBe(true);

    await page.getByRole('button', { name: 'Sort by Company name' }).click();
    await expect(page).toHaveURL(/sort=name/);
});

test('creates, edits and deletes a record, with validation', async ({ page }) => {
    await signIn(page, accounts.admin);
    await page.goto('r/amenities/new');

    // Required field left empty: the server's rule shows under the input.
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('This field is required.')).toBeVisible();

    const name = `E2E amenity ${Date.now()}`;
    await page.getByLabel('Amenity').fill(name);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('heading', { name })).toBeVisible();

    // A second one with the same name breaks the Unique rule.
    await page.goto('r/amenities/new');
    await page.getByLabel('Amenity').fill(name);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('This value is already taken.')).toBeVisible();

    await page.goto('r/amenities');
    await page.getByPlaceholder('Search…').fill(name);
    await page.locator('main table tbody tr', { hasText: name }).getByRole('link').first().click();
    await page.getByRole('link', { name: 'Edit' }).click();
    await page.getByLabel('Amenity').fill(`${name} (edited)`);
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('heading', { name: `${name} (edited)` })).toBeVisible();

    await page.getByRole('link', { name: 'Edit' }).click();
    await page.getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page).toHaveURL(/r\/amenities$/);
    await page.getByPlaceholder('Search…').fill(name);
    await expect(page.getByText('No records match')).toBeVisible();
});

test('a viewer may look but not change', async ({ page }) => {
    await signIn(page, accounts.viewer);
    await page.goto('r/companies');
    await expect(page.locator('main table tbody tr').first()).toBeVisible();
    await expect(page.getByRole('link', { name: 'New company' })).toHaveCount(0);
    await expect(page.getByRole('navigation', { name: 'Menu' }).getByText('Users')).toHaveCount(0);
    await expect(page.getByRole('navigation', { name: 'Menu' }).getByText('Roles')).toHaveCount(0);

    // Straight to an edit address: no form for a viewer.
    await page.goto('r/companies/1/edit');
    await expect(page.getByRole('button', { name: 'Save' })).toHaveCount(0);
});

test('the page refuses an injected script', async ({ page }) => {
    await signIn(page, accounts.admin);
    const ran = await page.evaluate(async () => {
        (window as unknown as { pwned: boolean }).pwned = false;
        const s = document.createElement('script');
        s.textContent = 'window.pwned = true';
        document.body.appendChild(s);
        await new Promise((r) => setTimeout(r, 200));
        return (window as unknown as { pwned: boolean }).pwned;
    });
    expect(ran).toBe(false);
    // The browser reports the blocked script; that one is expected.
    const problems = (page as Page & { problems: string[] }).problems;
    problems.splice(0, problems.length, ...problems.filter((p) => !p.includes('Content Security Policy')));
});

test('edits a phone number right in the table', async ({ page }) => {
    await signIn(page, accounts.admin);
    await page.goto('r/companies');
    const row = page.locator('main table tbody tr').first();
    const name = (await row.locator('td').nth(2).innerText()).trim();

    // A value the field's Regex refuses keeps the input open with the rule.
    await row.getByRole('button', { name: 'Edit Phone' }).click();
    const input = row.getByRole('textbox', { name: 'Phone' });
    await input.fill('call me');
    await input.press('Enter');
    await expect(row.getByRole('alert')).toHaveText('The format is not valid.');

    // Escape leaves it as it was; Enter saves a good one.
    await input.press('Escape');
    await expect(input).toBeHidden();
    const phone = `+44 20 555 ${String(Date.now()).slice(-4)}`;
    await row.getByRole('button', { name: 'Edit Phone' }).click();
    await row.getByRole('textbox', { name: 'Phone' }).fill(phone);
    await row.getByRole('textbox', { name: 'Phone' }).press('Enter');
    await expect(row.getByRole('button', { name: 'Edit Phone' })).toHaveText(phone);

    // It reached the record: its page shows it after a reload.
    await page.reload();
    await expect(page.locator('main table tbody tr', { hasText: name }).first()).toContainText(phone);
});

test('downloads the list as an Excel workbook', async ({ page }) => {
    await signIn(page, accounts.admin);
    await page.goto('r/companies');
    const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('link', { name: 'Export as Excel' }).click()]);
    expect(download.suggestedFilename()).toMatch(/^companies-\d{4}-\d{2}-\d{2}\.xlsx$/);
});

test('picks a theme, a mode and a density, kept across reloads', async ({ page }) => {
    await signIn(page, accounts.admin);
    await page.goto('appearance');
    const html = page.locator('html');
    await expect(html).toHaveAttribute('data-theme', 'classic');

    await page.getByRole('radio', { name: /Slate/ }).click();
    await page.getByRole('radio', { name: 'Dark' }).click();
    await page.getByRole('radio', { name: 'Compact' }).click();
    await expect(html).toHaveAttribute('data-theme', 'slate');
    await expect(html).toHaveAttribute('data-mode', 'dark');
    await expect(html).toHaveAttribute('data-density', 'compact');

    // Applied before the first paint on the next page, and the tokens follow.
    await page.goto('r/companies');
    await expect(html).toHaveAttribute('data-theme', 'slate');
    const canvas = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
    expect(canvas).toBe('rgb(14, 17, 22)');

    // Back to the defaults for the other tests.
    await page.goto('appearance');
    await page.getByRole('radio', { name: /Classic/ }).click();
    await page.getByRole('radio', { name: 'System' }).click();
    await page.getByRole('radio', { name: 'Comfortable' }).click();
    await expect(html).toHaveAttribute('data-theme', 'classic');
});
