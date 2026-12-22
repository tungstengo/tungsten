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
