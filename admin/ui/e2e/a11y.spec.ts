import { accounts, expect, rows, signIn, test } from './panel';

// The panel for someone who does not see it or does not use a mouse.

test.beforeEach(({ page }) => signIn(page, accounts.admin));

test('a page names the browser tab and takes the focus', async ({ page }) => {
    const title = (name: string | RegExp) => page.getByRole('heading', { level: 1, name });
    await expect(page).toHaveTitle('Overview · Business Directory');

    await page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: 'Companies' }).focus();
    await page.keyboard.press('Enter');
    await expect(title('Companies')).toBeFocused();
    await expect(page).toHaveTitle('Companies · Business Directory');

    // A search is the same page: the focus stays where the user types.
    const search = page.getByRole('main').getByRole('searchbox');
    await search.fill('harbour');
    await expect(page).toHaveURL(/search=harbour/);
    await expect(search).toBeFocused();

    const record = rows(page).first().getByRole('link').first();
    const name = (await record.innerText()).trim();
    await record.focus();
    await page.keyboard.press('Enter');
    await expect(title(name)).toBeFocused();
    await expect(page).toHaveTitle(`${name} · Business Directory`);

    await page.goBack();
    await expect(title('Companies')).toBeFocused();
    await page.goto('r/nothing-here');
    await expect(title(/./)).toBeVisible();
});

test('the menu can be skipped', async ({ page }) => {
    await page.goto('r/companies');
    await expect(rows(page).first()).toBeVisible();
    await page.keyboard.press('Tab');
    const skip = page.getByRole('link', { name: 'Skip to content' });
    await expect(skip).toBeFocused();
    expect((await skip.boundingBox())!.width).toBeGreaterThan(80);
    await page.keyboard.press('Enter');
    await expect(page.getByRole('heading', { name: 'Companies', level: 1 })).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(page.getByRole('main').getByRole('searchbox')).toBeFocused();
});

test('a list says how it is sorted, what a search found and what a cell holds', async ({ page }) => {
    await page.goto('r/companies');
    const table = page.getByRole('table', { name: 'Companies' });
    const city = table.getByRole('columnheader', { name: 'City' });
    await expect(city).toHaveAttribute('aria-sort', 'none');
    await city.getByRole('button').click();
    await expect(city).toHaveAttribute('aria-sort', 'ascending');
    await city.getByRole('button').click();
    await expect(city).toHaveAttribute('aria-sort', 'descending');

    const phone = rows(page).first().getByRole('button', { name: 'Edit Phone' });
    await expect(phone).toHaveAccessibleName(`${(await phone.innerText()).trim()} Edit Phone`);

    await page.getByRole('main').getByRole('searchbox').fill('zzzzqq');
    await expect(page.getByRole('main').getByRole('status').first()).toHaveText('0 records');
});

test('a filter is picked from the keyboard', async ({ page }) => {
    await page.goto('r/companies');
    const chip = (name: string) => page.getByRole('main').getByRole('button', { name: new RegExp(`^${name}`) });
    const pointed = (name: string) => page.getByRole('option', { name, exact: true });
    // The list and the search box say which option the keyboard is on.
    const on = async (name: string) => {
        const id = await pointed(name).getAttribute('id');
        await expect(page.locator(':focus')).toHaveAttribute('aria-activedescendant', id!);
    };

    await chip('City').last().focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('listbox', { name: 'City' })).toBeFocused();
    const second = (await page.getByRole('listbox', { name: 'City' }).getByRole('option').nth(1).innerText()).trim();
    await page.keyboard.press('ArrowDown');
    await on(second);
    await page.keyboard.press('Enter');
    await expect(chip(`City: ?${second}`)).toBeFocused();
    await expect(page).toHaveURL(new RegExp(`city.*=${second}`));

    await chip('Category').last().focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('combobox', { name: 'Search' })).toBeFocused();
    await page.keyboard.type('pharm');
    await expect(page.getByRole('listbox', { name: 'Category' }).getByRole('option')).toHaveCount(1);
    await on('Pharmacy');
    await page.keyboard.press('Enter');
    await expect(chip('Category: ?Pharmacy')).toBeFocused();

    await page.keyboard.press('Enter');
    await expect(page.getByRole('combobox', { name: 'Search' })).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(chip('Category: ?Pharmacy')).toBeFocused();
});

test('the controls of a row say whose they are', async ({ page }) => {
    await page.goto('r/companies');
    const row = rows(page).first();
    const name = (await row.getByRole('link').first().innerText()).trim();
    await expect(row.getByRole('checkbox', { name: `Select row: ${name}`, exact: true })).toBeVisible();
    await expect(row.getByRole('button', { name: `Row actions: ${name}`, exact: true })).toBeVisible();
    for (const th of await page.getByRole('main').getByRole('columnheader').all()) await expect(th).toHaveAccessibleName(/\S/);
});

test('a table wider than the page scrolls from the keyboard', async ({ page }) => {
    await page.goto('p/health');
    const boxes = page.getByRole('main').getByRole('region');
    await expect(page.getByRole('main').getByRole('table').first()).toBeVisible();
    await expect(boxes).toHaveCount(0);
    await page.setViewportSize({ width: 375, height: 800 });
    await boxes.first().focus();
    await page.keyboard.press('ArrowRight');
    await expect.poll(() => boxes.first().evaluate((el) => el.scrollLeft)).toBeGreaterThan(0);
});
