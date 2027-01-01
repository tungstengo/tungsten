import { accounts, expect, newCompany, rows, signIn, test, toast, unique, type Locator, type Page } from './panel';

const chip = (page: Page, name: string) => page.locator('main').getByRole('button', { name, exact: true });
const total = async (page: Page) => Number((await page.getByText(/^\d+–\d+ of \d+$/).innerText()).split(' of ')[1]);
const everyRow = (page: Page, text: string) => expect.poll(async () => (await rows(page).allInnerTexts()).every((r) => r.includes(text))).toBe(true);

test.beforeEach(({ page }) => signIn(page, accounts.admin));

test('filters narrow the list, stay in the address and clear', async ({ page }) => {
    await page.goto('r/companies');
    await expect(rows(page)).toHaveCount(25);
    const all = await total(page);

    await chip(page, 'City').click();
    await page.getByRole('option', { name: 'Berlin' }).click();
    await expect(page).toHaveURL(/filter%5Bcity%5D=Berlin/);
    await everyRow(page, 'Berlin');
    const berlin = await total(page);
    expect(berlin).toBeLessThan(all);

    await chip(page, 'Status').click();
    await page.getByRole('option', { name: 'Draft' }).click();
    await expect.poll(() => total(page)).toBeLessThan(berlin);
    for (const s of await rows(page).getByRole('switch').all()) await expect(s).toHaveAttribute('aria-checked', 'false');
    const both = await total(page);

    // The address is the whole state: a reload shows the same list.
    await page.reload();
    await expect(page.getByRole('button', { name: 'City: Berlin' })).toBeVisible();
    await expect.poll(() => total(page)).toBe(both);

    await page.getByRole('button', { name: 'Clear City filter' }).click();
    await expect(page.getByRole('button', { name: 'Status: Draft' })).toBeVisible();
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await expect.poll(() => total(page)).toBe(all);
});

test('number, date, text and looked-up filters', async ({ page }) => {
    await page.goto('r/companies');
    await chip(page, 'Employees').click();
    await page.getByLabel('Min', { exact: true }).fill('10');
    await page.getByLabel('Max', { exact: true }).fill('20');
    await page.getByRole('button', { name: 'Apply' }).click();
    await expect(page.getByRole('button', { name: 'Employees: 10 – 20' })).toBeVisible();
    await page.getByRole('button', { name: 'Clear Employees filter' }).click();

    // A number is typed as the list shows it, with its thousands set apart.
    await chip(page, 'Employees').click();
    await page.getByLabel('Min', { exact: true }).fill('1,000');
    await page.getByRole('button', { name: 'Apply' }).click();
    await expect(page).toHaveURL(/employees.*min.*=1000/);
    await expect(page.getByRole('button', { name: /^Employees: ≥ 1,000/ })).toBeVisible();
    await page.getByRole('button', { name: 'Clear Employees filter' }).click();

    // One that cannot be read is said so, and filters nothing.
    await chip(page, 'Employees').click();
    await page.getByLabel('Min', { exact: true }).fill('many');
    await page.getByRole('button', { name: 'Apply' }).click();
    await expect(page.getByRole('alert')).toHaveText('Enter a number.');
    await expect(page.getByLabel('Min', { exact: true })).toHaveAttribute('aria-invalid', 'true');
    await expect(page).not.toHaveURL(/employees/);
    await page.keyboard.press('Escape');

    // An amount is typed as the list shows it, not in cents.
    await chip(page, 'Min. order').click();
    await page.getByLabel('Min (€)').fill('10.50');
    await page.getByRole('button', { name: 'Apply' }).click();
    await expect(page).toHaveURL(/min_order.*10\.50/);
    await expect(page.getByRole('button', { name: /^Min\. order.*€10\.50/ })).toBeVisible();
    await page.getByRole('button', { name: 'Clear Min. order filter' }).click();

    await chip(page, 'Category').click();
    await page.getByPlaceholder('Type to search…').fill('Pharm');
    await page.getByRole('option', { name: 'Pharmacy' }).click();
    await expect(page.getByRole('button', { name: 'Category: Pharmacy' })).toBeVisible();
    await everyRow(page, 'Pharmacy');
    await page.getByRole('button', { name: 'Clear Category filter' }).click();

    await chip(page, 'Phone').click();
    await page.getByLabel('Contains').fill('+49 30');
    await page.getByRole('button', { name: 'Apply' }).click();
    await everyRow(page, '+49 30');
    await page.getByRole('button', { name: 'Clear Phone filter' }).click();

    // Nothing was added in 1990: the list says so rather than "no records".
    await chip(page, 'Added').click();
    await page.getByLabel('To', { exact: true }).fill('1990-01-31');
    await page.getByRole('button', { name: 'Apply' }).click();
    await expect(page.getByText('No records match these filters.')).toBeVisible();

    // Escape closes a chip without applying.
    await chip(page, 'Employees').click();
    await page.getByLabel('Min', { exact: true }).fill('5');
    await page.keyboard.press('Escape');
    await expect(page.getByLabel('Min', { exact: true })).toBeHidden();
    await expect(page).not.toHaveURL(/employees/);
});

// Fourteen hours ahead of UTC, most records fall on another day than in UTC.
test.describe('in a time zone far from UTC', () => {
    test.use({ timezoneId: 'Pacific/Kiritimati' });
    const dayThere = (iso: string) => new Date(Date.parse(iso) + 14 * 3600_000).toISOString().slice(0, 10);

    test('a date filter takes the days the list shows', async ({ page }) => {
        await page.goto('r/companies');
        await expect(rows(page)).toHaveCount(25);
        const added = () => rows(page).locator('time').evaluateAll((all) => all.map((t) => (t as HTMLTimeElement).dateTime));
        const between = (await added()).find((iso) => iso.length > 10 && dayThere(iso) !== iso.slice(0, 10));
        expect(between).toBeTruthy();
        const day = dayThere(between!);

        await chip(page, 'Added').click();
        await page.getByLabel('From', { exact: true }).fill(day);
        await page.getByLabel('To', { exact: true }).fill(day);
        await page.getByRole('button', { name: 'Apply' }).click();
        const onlyThatDay = async () => (await added()).every((iso) => dayThere(iso) === day) && (await added()).includes(between!);
        await expect.poll(onlyThatDay).toBe(true);

        // Opened from its address, the list is the same.
        await page.reload();
        await expect(rows(page).first()).toBeVisible();
        await expect.poll(onlyThatDay).toBe(true);
    });
});

test('a list with nothing to choose between has no tab bar', async ({ page }) => {
    await page.goto('r/categories');
    await expect(rows(page).first()).toBeVisible();
    await expect(page.getByRole('navigation', { name: 'Views' })).toHaveCount(0);
    // A search can still be saved, from beside the list's tools.
    await page.goto('r/categories?search=caf');
    await expect(page.getByRole('button', { name: 'Save view' })).toBeVisible();
    await page.goto('r/companies');
    await expect(page.getByRole('navigation', { name: 'Views' })).toBeVisible();
});

test('a long list writes its numbers one way: over it, on its tab and under it', async ({ page }) => {
    await page.route('**/api/r/companies?*', async (route) => {
        const res = await route.fetch();
        await route.fulfill({ response: res, json: { ...(await res.json()), total: 9040, last_page: 362 } });
    });
    await page.route('**/api/r/companies/counts*', async (route) => {
        const res = await route.fetch();
        await route.fulfill({ response: res, json: { ...(await res.json()), all: 9040 } });
    });
    // Opened from the menu: a list opened by its address comes with the page.
    await page.goto('r/categories');
    await page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: /Companies/ }).click();
    await expect(page.locator('main').getByText('9,040 records')).toBeVisible();
    await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'All 9,040' })).toBeVisible();
    await expect(page.getByText('1–25 of 9,040')).toBeVisible();
});

test('an empty list offers its first record', async ({ page }) => {
    await page.route('**/api/r/categories?**', (route) =>
        route.fulfill({ json: { data: [], current_page: 1, last_page: 1, per_page: 25, total: 0, sort: 'name' } }));
    // Opened from the menu: the first page's own list comes with it, unasked.
    await page.goto('r/companies');
    await page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: /Categories/ }).click();
    await expect(page.getByText('No records yet.')).toBeVisible();
    await expect(page.locator('main').getByRole('link', { name: 'New category' })).toHaveCount(2);
    await page.locator('main').getByRole('link', { name: 'New category' }).last().click();
    await expect(page).toHaveURL(/categories\/create$/);
});

test('saves the list as a view, opens it again and deletes it', async ({ page, problems }) => {
    await page.goto('r/companies?sort=name&filter%5Bcity%5D=Paris');
    await page.getByRole('button', { name: 'Save view' }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('button', { name: 'Save view' })).toBeDisabled();
    const name = unique('Paris');
    await dialog.getByLabel('View name').fill(name);
    await dialog.getByRole('button', { name: 'Save view' }).click();
    await toast(page, 'View saved.');

    await page.goto('r/companies');
    await page.getByRole('button', { name, exact: true }).click();
    await everyRow(page, 'Paris');
    await expect(page).toHaveURL(/sort=name/);
    await expect(page.getByRole('button', { name, exact: true })).toHaveAttribute('aria-current', 'page');

    // One that could not be deleted is still there, and says why.
    await page.route('**/api/views/*', (route) => route.fulfill({ status: 500, json: { message: 'Out of order.' } }));
    await page.getByRole('button', { name: `Delete view ${name}` }).click();
    await toast(page, 'Out of order.');
    await expect(page.getByRole('button', { name, exact: true })).toBeVisible();
    await page.unroute('**/api/views/*');
    problems.length = 0;
    await page.getByRole('button', { name: `Delete view ${name}` }).click();
    await expect(page.getByRole('button', { name, exact: true })).toHaveCount(0);
});

// The search waits a moment for the next letter. What is clicked in that
// moment stays: both are done in one go here, as no two calls are that fast.
test('a tab, a sort and a filter chosen while the search waits are kept', async ({ page }) => {
    const typeAndClick = (button: Locator, text: string) => button.evaluate((el: HTMLElement, value) => {
        const box = document.querySelector<HTMLInputElement>('main input[type=search]')!;
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(box, value);
        box.dispatchEvent(new Event('input', { bubbles: true }));
        el.click();
    }, text);
    await page.goto('r/companies');
    await expect(rows(page)).toHaveCount(25);
    await typeAndClick(page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: /^Published/ }), 'a');
    await expect(page).toHaveURL(/search=a/);
    await expect(page).toHaveURL(/tab=/);
    await typeAndClick(page.locator('main thead').getByRole('button', { name: 'Sort by Company' }), 'ar');
    await expect(page).toHaveURL(/search=ar/);
    await expect(page).toHaveURL(/sort=/);
    await expect(page).toHaveURL(/tab=/);
    await chip(page, 'City').click();
    await typeAndClick(page.getByRole('option', { name: 'Berlin' }), 'a');
    await expect(page).toHaveURL(/search=a(&|$)/);
    await expect(page).toHaveURL(/filter%5Bcity%5D=Berlin/);
    await expect(page).toHaveURL(/sort=/);
    await everyRow(page, 'Berlin');
});

// The viewer may not open the companies' trash, whose tab the views stand
// before.
test('a user without the trash saves a view too', async ({ page }) => {
    await signIn(page, accounts.viewer);
    await page.goto('r/companies?sort=name&filter%5Bcity%5D=Paris');
    await expect(rows(page).first()).toBeVisible();
    const views = page.getByRole('navigation', { name: 'Views' });
    await expect(views.getByRole('button', { name: /^All/ })).toBeVisible();
    await expect(views.getByRole('button', { name: /^Trash/ })).toHaveCount(0);
    await views.getByRole('button', { name: 'Save view' }).click();
    const name = unique('Paris');
    await page.getByRole('dialog').getByLabel('View name').fill(name);
    await page.getByRole('dialog').getByRole('button', { name: 'Save view' }).click();
    await toast(page, 'View saved.');
    await expect(views.getByRole('button', { name, exact: true })).toHaveAttribute('aria-current', 'page');
    await page.getByRole('button', { name: `Delete view ${name}` }).click();
    await expect(page.getByRole('button', { name, exact: true })).toHaveCount(0);
});

test('pages, rows per page and columns', async ({ page }) => {
    await page.goto('r/companies');
    // The name alone: "41 seconds ago" beside it moves on.
    const top = rows(page).first().getByRole('link').first();
    const first = await top.innerText();
    await page.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(page).toHaveURL(/page=2/);
    await expect.poll(() => top.innerText()).not.toBe(first);
    await page.goBack();
    await expect.poll(() => top.innerText()).toBe(first);

    await page.getByLabel('Rows per page').selectOption('10');
    await expect(rows(page)).toHaveCount(10);

    const price = page.locator('main thead').getByText('Price', { exact: true });
    await expect(price).toHaveCount(0);
    await page.getByRole('button', { name: 'Columns' }).click();
    await page.getByLabel('Price', { exact: true }).check();
    await expect(price).toBeVisible();
    await page.reload();
    await expect(price).toBeVisible();
    await page.getByRole('button', { name: 'Columns' }).click();
    await page.getByRole('button', { name: 'Reset' }).click();
    await expect(price).toHaveCount(0);
});

test('bulk actions run on the selected rows only', async ({ page }) => {
    const name = unique('Bulk');
    for (const n of [1, 2, 3]) await newCompany(page, `${name} no${n}`);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    await expect(rows(page)).toHaveCount(3);
    const row = (n: number) => rows(page).filter({ hasText: `no${n}` });
    const live = (n: number) => row(n).getByRole('switch');

    await row(1).getByLabel('Select row').check();
    await row(2).getByLabel('Select row').check();
    await page.getByRole('toolbar', { name: '2 selected' }).getByRole('button', { name: 'Publish', exact: true }).click();
    await toast(page, 'Published 2 companies.');
    await expect(live(1)).toHaveAttribute('aria-checked', 'true');
    await expect(live(2)).toHaveAttribute('aria-checked', 'true');
    await expect(live(3)).toHaveAttribute('aria-checked', 'false');

    // A row's menu offers only what changes it: a live company can be taken
    // down, a draft published.
    for (const [n, offered, left] of [[1, 'Unpublish', 'Publish'], [3, 'Publish', 'Unpublish']] as const) {
        await row(n).getByRole('button', { name: 'Row actions' }).click();
        await expect(page.getByRole('menuitem', { name: offered, exact: true })).toBeVisible();
        await expect(page.getByRole('menuitem', { name: left, exact: true })).toHaveCount(0);
        await page.keyboard.press('Escape');
    }

    // The selection is gone with the action, and Clear drops a new one.
    await expect(page.getByRole('toolbar')).toHaveCount(0);
    await page.getByLabel('Select all on this page').check();
    await expect(page.getByRole('toolbar', { name: '3 selected' })).toBeVisible();
    await page.getByRole('button', { name: 'Clear selection' }).click();
    await expect(page.getByRole('toolbar')).toHaveCount(0);
});

// companies makes n companies whose names start alike, without their form.
async function companies(page: Page, name: string, n: number) {
    await page.goto('r/companies');
    await page.evaluate(async ([name, n]) => {
        const admin = (window as unknown as { Admin: { path: string; request: (method: string, url: string, body?: unknown) => Promise<{ data: { id: number }[] }> } }).Admin;
        const category = (await admin.request('GET', `${admin.path}/api/r/categories?per_page=1`)).data[0].id;
        for (let i = 1; i <= n; i++) {
            await admin.request('POST', `${admin.path}/api/r/companies`, { name: `${name} no${i}`, slug: `${name} no${i}`.toLowerCase().replaceAll(' ', '-'), category_id: category, city: 'London', phone: '+44 20 555 0199' });
        }
    }, [name, n] as const);
}

test('a shorter page drops the selection, so no action runs on rows out of sight', async ({ page }) => {
    const name = unique('Short');
    await companies(page, name, 11);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    await expect(rows(page)).toHaveCount(11);
    await page.getByLabel('Select all on this page').check();
    await expect(page.getByRole('toolbar', { name: '11 selected' })).toBeVisible();

    await page.getByLabel('Rows per page').selectOption('10');
    await expect(rows(page)).toHaveCount(10);
    await expect(page.getByRole('toolbar')).toHaveCount(0);
});

// The rows of before stay on the screen until the next page is there. Ticked
// then, they were deleted from a page that shows none of them.
test('rows on their way out cannot be selected', async ({ page }) => {
    await page.goto('r/companies');
    await expect(rows(page)).toHaveCount(25);
    let answer = () => {};
    const held = new Promise<void>((done) => (answer = done));
    await page.route('**/api/r/companies?*page=2*', async (route) => {
        await held;
        await route.continue();
    });
    const all = page.getByLabel('Select all on this page');
    const one = page.getByLabel(/^Select row/).first();
    await expect(all).toBeEnabled();
    await page.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(all).toBeDisabled();
    await expect(one).toBeDisabled();
    // Nor can what is in them be changed, which the page would not show.
    const controls = [rows(page).getByRole('switch'), rows(page).getByRole('button', { name: /^Row actions/ }), rows(page).getByRole('button', { name: /Edit City$/ })];
    for (const control of controls) await expect(control.first()).toBeDisabled();
    answer();
    await expect(all).toBeEnabled();
    for (const control of controls) await expect(control.first()).toBeEnabled();
    await all.check();
    await expect(rows(page).getByRole('checkbox', { checked: true })).toHaveCount(await rows(page).count());
});

test('a last page that was emptied gives way to the one before it', async ({ page }) => {
    const name = unique('Last');
    await companies(page, name, 11);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    await page.getByLabel('Rows per page').selectOption('10');
    await page.getByRole('button', { name: 'Next', exact: true }).click();
    await expect(page.getByText('11–11 of 11', { exact: true })).toBeVisible();

    await page.getByLabel('Select all on this page').check();
    await page.getByRole('toolbar').getByRole('button', { name: 'Delete' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(page.getByText('1–10 of 10', { exact: true })).toBeVisible();
    await expect(rows(page)).toHaveCount(10);
    await expect(page).not.toHaveURL(/page=/);

    // So does an old link to a page the list no longer has.
    await page.goto(`r/companies?search=${encodeURIComponent(name)}&page=99`);
    await expect(rows(page)).toHaveCount(10);
    await expect(page.getByText('1–10 of 10', { exact: true })).toBeVisible();
});

test('an action with a form checks it, then runs', async ({ page }) => {
    const name = unique('Mover');
    await newCompany(page, name);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    await rows(page).getByRole('button', { name: 'Row actions' }).click();
    await page.getByRole('menuitem', { name: 'Move to category' }).click();

    // From its row the form starts on the company's own category.
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('button', { name: 'New category' })).toContainText('Café');
    await dialog.getByRole('button', { name: 'New category' }).click();
    await dialog.getByRole('option', { name: 'Grocery' }).click();
    await dialog.getByRole('switch').click();
    await expect(dialog.locator('footer p')).toHaveCount(0); // it asks nothing more
    await dialog.getByRole('button', { name: 'Move to category' }).click();
    await toast(page, 'Moved 1 company.');
    await expect(rows(page)).toContainText('Grocery');
    await expect(rows(page).getByRole('switch')).toHaveAttribute('aria-checked', 'true');

    // For several companies at once it starts empty, and asks for one.
    await page.goto('r/companies');
    await page.getByLabel('Select all on this page').check();
    await page.getByRole('toolbar').getByRole('button', { name: 'Move to category' }).click();
    await dialog.getByRole('button', { name: 'Move to category' }).click();
    await expect(dialog.getByText('This field is required.')).toBeVisible();
    await dialog.getByRole('button', { name: 'Cancel' }).click();
});

test('the row menu stays with its row: open while the table scrolls under it, closed when the row moves', async ({ page }) => {
    await page.setViewportSize({ width: 780, height: 500 });
    await page.goto('r/companies');
    const button = rows(page).first().getByRole('button', { name: 'Row actions' });
    await expect(button).toBeAttached();
    // In one go, as a click right after a scroll is.
    await button.evaluate((el: HTMLElement) => {
        el.closest('table')!.parentElement!.scrollTo({ left: 30, behavior: 'instant' });
        el.click();
    });
    const menu = page.getByRole('menu');
    await page.evaluate(() => new Promise((r) => setTimeout(r, 200)));
    await expect(menu).toBeVisible();
    // Sideways the button stays where it is, and so does its menu.
    const table = page.locator('main table');
    expect(await table.evaluate((el) => { el.parentElement!.scrollTo({ left: 0, behavior: 'instant' }); return el.parentElement!.scrollWidth - el.parentElement!.clientWidth; })).toBeGreaterThan(30);
    await page.evaluate(() => new Promise((r) => setTimeout(r, 200)));
    await expect(menu).toBeVisible();
    await table.evaluate((el) => {
        let box = el.parentElement;
        while (box && box.scrollHeight <= box.clientHeight + 40) box = box.parentElement;
        box!.scrollBy({ top: 40, behavior: 'instant' });
    });
    await expect(menu).toHaveCount(0);
});

test('a record goes to the trash, comes back, and goes for good', async ({ page }) => {
    const name = unique('Binned');
    await newCompany(page, name);
    const list = `r/companies?search=${encodeURIComponent(name)}`;
    const row = page.locator('main tbody tr', { hasText: name });
    const dialog = page.getByRole('dialog');
    const act = async (item: string) => {
        await row.getByRole('button', { name: 'Row actions' }).click();
        await page.getByRole('menuitem', { name: item, exact: true }).click();
    };

    await page.goto(list);
    await act('Delete');
    await expect(dialog).toContainText('You can restore it from the trash.');
    // A screen reader reads its title and question; it opens on Cancel, so
    // a key pressed too soon deletes nothing.
    await expect(dialog).toHaveAccessibleName(/./);
    await expect(dialog).toHaveAccessibleDescription(/You can restore it from the trash\./);
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused();
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(row).toHaveCount(1);
    await act('Delete');
    await dialog.getByRole('button', { name: 'Delete' }).click();
    await toast(page, '1 record moved to the trash.');
    await expect(row).toHaveCount(0);

    await page.getByRole('button', { name: /^Trash/ }).click();
    await act('Restore');
    await toast(page, '1 record restored.');
    await page.goto(list);
    await expect(row).toHaveCount(1);

    await act('Delete');
    await dialog.getByRole('button', { name: 'Delete' }).click();
    await toast(page, '1 record moved to the trash.');
    await page.getByRole('button', { name: /^Trash/ }).click();
    await act('Delete forever');
    await dialog.getByRole('button', { name: 'Delete forever' }).click();
    await toast(page, '1 record deleted.');
    await expect(row).toHaveCount(0);
});

test('a switch that could not be saved goes back', async ({ page }) => {
    const name = unique('Switch');
    await newCompany(page, name);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    const published = rows(page).getByRole('switch');
    const writes = '**/api/r/companies/*';
    await page.route(writes, (route) => (route.request().method() === 'PATCH' ? route.fulfill({ status: 422, json: { message: 'No.' } }) : route.continue()));
    await published.click();
    await toast(page, 'Could not save the change.');
    await expect(page.locator('[aria-live=polite] .lucide-circle-alert')).toBeVisible(); // and no check mark
    await expect(published).toHaveAttribute('aria-checked', 'false');

    await page.unroute(writes);
    await published.click();
    await expect(published).toHaveAttribute('aria-checked', 'true');
    await page.reload();
    await expect(published).toHaveAttribute('aria-checked', 'true');
});

test('a refused switch leaves the one beside it alone', async ({ page }) => {
    const name = unique('Pair');
    await companies(page, name, 2);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    const first = rows(page).nth(0).getByRole('switch');
    const second = rows(page).nth(1).getByRole('switch');
    const before = [await first.getAttribute('aria-checked'), await second.getAttribute('aria-checked')];
    const other = before[1] === 'true' ? 'false' : 'true';
    let refuse = () => {};
    const held = new Promise<void>((done) => (refuse = done));
    let asked = 0;
    await page.route('**/api/r/companies/*', async (route) => {
        if (route.request().method() !== 'PATCH' || asked++ > 0) return route.fallback();
        await held;
        await route.fulfill({ status: 422, json: { message: 'No.' } });
    });
    await first.click();
    const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.ok());
    await second.click();
    await saved;
    refuse();
    await toast(page, 'Could not save the change.');
    await expect(first).toHaveAttribute('aria-checked', before[0]!);
    await expect(second).toHaveAttribute('aria-checked', other);
    await page.reload();
    await expect(second).toHaveAttribute('aria-checked', other);
});

// The cell showed 1.000 as one cent, and the next click on it saved that.
test('an amount with its thousands set apart is shown as it was saved', async ({ page }) => {
    const name = unique('Priced');
    await companies(page, name, 1);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    await page.getByRole('button', { name: 'Columns' }).click();
    await page.getByLabel('Min. order', { exact: true }).check();
    await page.keyboard.press('Escape');
    const cell = rows(page).getByRole('button', { name: 'Edit Min. order' });
    const box = rows(page).getByRole('textbox', { name: 'Min. order' });
    let writes = 0;
    page.on('request', (r) => (writes += r.method() === 'PATCH' ? 1 : 0));
    for (const typed of ['1.000', '1,000.00']) {
        await cell.click();
        await box.fill(typed);
        await box.press('Enter');
        await expect(cell).toHaveText('€1,000.00');
        await cell.click();
        await expect(box).toHaveValue('1000.00');
        await box.blur();
        await expect(cell).toHaveText('€1,000.00');
        await cell.click();
        await box.fill('12.50');
        await box.press('Enter');
        await expect(cell).toHaveText('€12.50');
    }
    expect(writes).toBe(4);
    // One that is refused stays in its box.
    await cell.click();
    await box.fill('1,250.50');
    await box.press('Enter');
    await expect(rows(page).getByRole('alert')).toHaveText('Must be 1,000 or less.');
    await expect(box).toHaveValue('1,250.50');
});

test('the header of the column a list starts from turns the list round', async ({ page }) => {
    await page.goto('r/companies');
    const added = page.getByRole('columnheader', { name: 'Added' });
    await expect(added).toHaveAttribute('aria-sort', 'descending');
    await added.getByRole('button').click();
    await expect(added).toHaveAttribute('aria-sort', 'ascending');
    await added.getByRole('button').click();
    await expect(added).toHaveAttribute('aria-sort', 'descending');
    await added.getByRole('button').click();
    await expect(added).toHaveAttribute('aria-sort', 'ascending');
});

// The panel went blank, and stayed so: the date is in the address.
test('a filter by a day that is none is shown as it was typed', async ({ page }) => {
    await page.goto('r/companies?filter[created_at][from]=20266-01-01');
    await expect(page.getByRole('button', { name: /^Added: ≥ 20266-01-01/ })).toBeVisible();
});

test('a list that fails to load says so and tries again', async ({ page, problems }) => {
    const lists = '**/api/r/amenities?*';
    await page.goto('activity');
    await page.route(lists, (route) => route.fulfill({ status: 500, json: { message: 'The database is away.' } }));
    await page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: 'Amenities' }).click();
    await expect(page.getByText('The database is away.')).toBeVisible({ timeout: 15_000 });
    await page.unroute(lists);
    await page.getByRole('button', { name: 'Try again' }).click();
    await expect(rows(page).first()).toBeVisible();
    // The browser logs the failures this test made.
    problems.splice(0, problems.length, ...problems.filter((p) => !p.includes('status of 500')));
});

test('imports a CSV only when every row is right', async ({ page }) => {
    const name = unique('Import');
    await page.goto('r/companies');
    await page.getByRole('button', { name: 'Import CSV' }).click();
    const dialog = page.getByRole('dialog');
    const choose = (csv: string) => dialog.locator('input[type=file]').setInputFiles({ name: 'companies.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });

    await choose(`name,category_id,city,phone,shoe size\n${name} A,1,London,+44 20 555 0111,42\n${name} B,1,Atlantis,call me,43\n`);
    await expect(dialog.getByText('2 problems')).toBeVisible();
    await expect(dialog.getByText('shoe size')).toBeVisible();
    await expect(dialog.getByRole('row', { name: /3.*City.*Choose one of the options/ })).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Import CSV' })).toBeDisabled();

    await choose(`name,category_id,city,phone\n${name} A,1,London,+44 20 555 0111\n${name} B,1,Paris,+33 1 555 0112\n`);
    await expect(dialog.getByText('ready to import')).toBeVisible();
    await dialog.getByRole('button', { name: 'Import 2 rows' }).click();
    await toast(page, '2 records imported.');
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    await expect(rows(page)).toHaveCount(2);
});

test('what the arrows picked in the search stays picked as records arrive', async ({ page }) => {
    await newCompany(page, unique('Category House'));
    let answer = () => {};
    const held = new Promise<void>((done) => (answer = done));
    await page.route('**/api/search?*', async (route) => {
        await held;
        await route.continue();
    });
    await page.goto('r/companies');
    await expect(rows(page).first()).toBeVisible();
    await page.keyboard.press('Control+k');
    const combo = page.getByRole('combobox', { name: 'Search records, pages and actions…' });
    const asked = page.waitForRequest('**/api/search?*');
    await combo.fill('categ');
    await page.keyboard.press('ArrowDown');
    const options = page.getByRole('dialog').getByRole('option');
    const picked = page.getByRole('dialog').getByRole('option', { selected: true });
    await expect(picked).toHaveText('New category');
    await asked;
    await expect(picked).toHaveText('New category');
    // The records are put above it.
    const before = await options.count();
    answer();
    await expect.poll(() => options.count()).toBeGreaterThan(before);
    await expect(picked).toHaveText('New category');
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/r\/categories\/create$/);
});

test('the keyboard: search everything, shortcuts and a new record', async ({ page }) => {
    const name = unique('Palette');
    const url = await newCompany(page, name);
    await page.goto('r/companies');
    await expect(rows(page).first()).toBeVisible();
    await page.keyboard.press('Control+k');
    const box = page.getByPlaceholder('Search records, pages and actions…');
    await box.fill(name);
    await expect(page.getByRole('option', { name: new RegExp(name) })).toBeVisible();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowUp');
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(url);

    // Focus stays in its input, which names the option the arrows are on;
    // a click on the option itself chooses it.
    await page.keyboard.press('Control+k');
    const combo = page.getByRole('combobox', { name: 'Search records, pages and actions…' });
    await combo.fill('compan');
    await page.keyboard.press('ArrowDown');
    // By what is selected, not by its place: records arrive above it.
    const active = page.getByRole('option', { selected: true });
    await expect(active).toHaveCount(1);
    await expect.poll(async () => (await combo.getAttribute('aria-activedescendant')) === (await active.getAttribute('id'))).toBe(true);
    await page.keyboard.press('Tab');
    await expect(combo).toBeFocused();
    await page.getByRole('option', { name: 'New company' }).click();
    await expect(page).toHaveURL(/r\/companies\/create$/);

    // Escape closes it and focus goes back where it was.
    await page.goto('r/companies');
    const search = page.getByRole('button', { name: /^Search/ }).locator('visible=true').first();
    await search.click();
    await combo.fill('zzzz nothing');
    await expect(page.getByText('Nothing matches “zzzz nothing”.')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(box).toBeHidden();
    await expect(search).toBeFocused();

    // The account menu: the arrow keys move through it, Escape closes it on
    // its button.
    const account = page.getByRole('button', { name: 'Account' }).locator('visible=true');
    await account.click();
    const menu = page.getByRole('menu', { name: 'Account' });
    await expect(menu.getByRole('menuitemradio').first()).toBeFocused();
    await page.keyboard.press('End');
    await expect(menu.getByRole('menuitem', { name: 'Sign out' })).toBeFocused();
    await page.keyboard.press('ArrowDown');
    await expect(menu.getByRole('menuitemradio').first()).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(menu).toBeHidden();
    await expect(account).toBeFocused();

    await page.goto('r/companies');
    await expect(rows(page).first()).toBeVisible();
    await page.keyboard.press('?');
    await expect(page.getByRole('heading', { name: 'Keyboard shortcuts' })).toBeVisible();
    await page.keyboard.press('Escape');
    await page.keyboard.press('n');
    await expect(page).toHaveURL(/r\/companies\/create$/);
    // A letter typed into a field is text, not a shortcut.
    await page.getByLabel('Company name').pressSequentially('gd n?');
    await expect(page.getByLabel('Company name')).toHaveValue('gd n?');
});

// On a small screen an action's form is taller than the window: its end and
// its buttons can be reached, and a refusal of one field is under it and in
// sight.
test('a long action form scrolls, and shows what its handler refuses', async ({ page }) => {
    await page.setViewportSize({ width: 800, height: 190 });
    await page.goto('r/companies');
    await page.getByRole('button', { name: 'Publish drafts' }).click();
    const dialog = page.getByRole('dialog');
    const send = dialog.getByRole('button', { name: 'Publish drafts' });
    await expect(send).toBeInViewport({ ratio: 1 });
    // The action's question is asked in its form, by the button.
    await expect(dialog.getByText('Put these companies on the site now?')).toBeInViewport({ ratio: 1 });
    await expect(send).toHaveAccessibleDescription('Put these companies on the site now?');
    await page.route('**/actions/publish_drafts', (route) =>
        route.fulfill({ status: 422, json: { message: 'The given data was invalid.', errors: { city: [{ rule: 'message', value: 'Nothing is waiting in this city.' }] } } }));
    await dialog.getByText('Leave empty to publish drafts in every city.').scrollIntoViewIfNeeded();
    await send.click();
    const refusal = dialog.getByText('Nothing is waiting in this city.');
    await expect(refusal).toBeInViewport();
    await expect(dialog.locator('#field-city')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);

    // The form is the window's height when it is longer, never more.
    await rows(page).first().getByRole('button', { name: 'Row actions' }).click();
    await page.getByRole('menuitem', { name: 'Move to category' }).click();
    const last = dialog.getByText('Publish them too');
    await last.scrollIntoViewIfNeeded();
    await expect(last).toBeInViewport();
    await expect(dialog.getByRole('button', { name: 'Move to category' })).toBeInViewport({ ratio: 1 });
});

// What an action reveals, such as a key it made, stays until its button is
// pressed: Escape, pressed once or twice, does not lose it.
test('a value an action reveals is there until it is closed', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    const key = 'tgk_9f2b7c41d0e64a5f8b3c1d2e4f60718293a4b5c6d7e8f901';
    await page.goto('r/companies');
    await page.route('**/actions/publish_drafts', (route) => route.fulfill({ json: { message: 'The key for the shop', count: 0, reveal: key, note: 'It is for the till.' } }));
    await page.getByRole('button', { name: 'Publish drafts' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Publish drafts' }).click();

    const dialog = page.getByRole('dialog', { name: 'The key for the shop' });
    await expect(dialog.getByRole('textbox')).toHaveValue(key);
    await expect(dialog.getByText('It is for the till.')).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Copy' })).toBeFocused();
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Copy' }).click();
    await expect(dialog.getByRole('button', { name: 'Copied' })).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(key);
    await dialog.getByRole('button', { name: 'Close' }).click();
    await expect(dialog).toHaveCount(0);
    expect(await page.content()).not.toContain(key);
});

// On a phone a row's menu is in sight without scrolling the table, beside
// the record's name, and nothing of the rows below lies over it when open.
test('a row menu is in reach on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto('r/companies');
    const row = rows(page).first();
    const menu = row.getByRole('button', { name: 'Row actions' });
    await expect(row.getByRole('link').first()).toBeInViewport();
    await expect(menu).toBeInViewport({ ratio: 1 });
    await menu.click();
    const items = page.getByRole('menuitem');
    await expect(items.first()).toBeVisible();
    // The topmost element over the whole right edge of the menu is the menu.
    const covered = await page.getByRole('menu').evaluate((el) => {
        const box = el.getBoundingClientRect();
        const over: string[] = [];
        for (let y = box.top + 4; y < box.bottom - 4; y += 6) {
            const top = document.elementFromPoint(box.right - 6, y);
            if (!el.contains(top)) over.push(`${top?.tagName} at ${Math.round(y)}`);
        }
        return over;
    });
    expect(covered).toEqual([]);
});

// The first hit is of the search before until the answer to this one comes.
test('Enter in the search waits for what was typed', async ({ page, problems }) => {
    const name = unique('Findme');
    await companies(page, name, 1);
    await page.goto('r/companies');
    await expect(rows(page).first()).toBeVisible();
    await page.keyboard.press('Control+k');
    const combo = page.getByRole('combobox', { name: 'Search records, pages and actions…' });
    const options = page.getByRole('dialog').getByRole('option');
    await combo.fill('Harbour');
    await expect(options.first()).toContainText('Harbour');
    await combo.fill(`${name} no1`);
    await combo.press('Enter');
    await expect(page.getByRole('heading', { level: 1 })).toContainText(name);

    // A search that failed is not one that found nothing.
    await page.route('**/api/search?*', (route) => route.fulfill({ status: 500, json: { message: 'The search is away.' } }));
    await page.keyboard.press('Control+k');
    await combo.fill('zzzzqq');
    await expect(page.getByRole('dialog').getByRole('alert')).toHaveText('The search is away.', { timeout: 15_000 });
    await expect(page.getByText(/^Nothing matches/)).toHaveCount(0);
    problems.splice(0, problems.length, ...problems.filter((p) => !p.includes('status of 500')));
});

// inNorth gives the page at url two tenants, North and South.
async function inNorth(page: Page, url: string) {
    const tenants = '&#34;tenants&#34;:[{&#34;id&#34;:1,&#34;name&#34;:&#34;North&#34;},{&#34;id&#34;:2,&#34;name&#34;:&#34;South&#34;}],&#34;tenant&#34;:{&#34;id&#34;:1,&#34;name&#34;:&#34;North&#34;},&#34;tenant_label&#34;:&#34;Branch&#34;,';
    await page.route(url, async (route) => {
        if (route.request().resourceType() !== 'document') return route.fallback();
        const answer = await route.fetch();
        const body = (await answer.text()).replace('&#34;schema&#34;:{', `&#34;schema&#34;:{${tenants}`);
        return route.fulfill({ response: answer, body });
    });
}

// The tenant was changed before the question: a form that stayed was saved
// into the other one.
test('an unsaved form is asked about before the tenant changes', async ({ page }) => {
    await inNorth(page, '**/r/companies/create');
    let asked = 0;
    let refused = true;
    await page.route('**/api/tenant', (route) => {
        asked++;
        return refused ? route.fulfill({ status: 403, json: { message: 'You do not belong to this workspace.' } }) : route.fulfill({ json: { redirect: '/admin/activity' } });
    });
    await page.goto('r/companies/create');
    await page.locator('#field-name').fill('Half done');
    const picker = page.getByLabel('Branch').first();
    page.once('dialog', (d) => d.dismiss());
    await picker.selectOption({ label: 'South' });
    await expect(picker).toBeEnabled();
    await expect(picker).toHaveValue('1');
    expect(asked).toBe(0);

    // One that is refused says so, and leaves the form and its question.
    page.once('dialog', (d) => d.accept());
    await picker.selectOption({ label: 'South' });
    await toast(page, 'You do not belong to this workspace.');
    await expect(picker).toBeEnabled();
    await expect(page.locator('#field-name')).toHaveValue('Half done');

    // Asked once, and not again by the browser.
    refused = false;
    const questions: string[] = [];
    page.on('dialog', (d) => {
        questions.push(d.type());
        void d.accept();
    });
    await picker.selectOption({ label: 'South' });
    await page.waitForURL(/activity/);
    expect(questions).toEqual(['confirm']);
});

// Someone who works in several tenants can change between them on a phone
// too, under the name the app has for them.
test('the tenant picker is there on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await inNorth(page, '**/r/companies');
    let picked: unknown;
    await page.route('**/api/tenant', (route) => {
        picked = route.request().postDataJSON();
        return route.fulfill({ json: { redirect: '/admin/activity' } });
    });
    await page.goto('r/companies');
    const picker = page.getByLabel('Branch').last();
    await expect(picker).toBeVisible();
    await picker.selectOption({ label: 'South' });
    await page.waitForURL(/activity/);
    expect(picked).toEqual({ id: 2 });
    await expect(page.getByLabel('Menu').last()).toHaveValue('#activity');
});

// A link opens a header action's form with its values, and runs nothing.
test('a link opens an action form filled in, and only opens it', async ({ page }) => {
    const ran: string[] = [];
    page.on('request', (r) => { if (r.method() === 'POST' && r.url().includes('/actions/')) ran.push(r.url()); });
    await page.goto('r/companies?sort=name&action=publish_drafts&action.city=Lisbon');
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('Publish drafts');
    await expect(dialog.locator('#field-city')).toHaveValue('Lisbon');
    // The address no longer asks for it, and keeps the rest.
    await expect(page).toHaveURL(/r\/companies\?sort=name$/);
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);
    await page.reload();
    await expect(rows(page).first()).toBeVisible();
    await expect(dialog).toHaveCount(0);

    // Not for a row's action, one without a form, or one that is not there.
    for (const name of ['duplicate', 'delete', 'publish', 'nothing']) {
        await page.goto(`r/companies?action=${name}`);
        await expect(rows(page).first()).toBeVisible();
        await expect(page).toHaveURL(/r\/companies$/);
        await expect(page.getByRole('dialog')).toHaveCount(0);
    }
    expect(ran).toEqual([]);
});

test("a hidden field of an action's form is not drawn, and its value goes along", async ({ page }) => {
    // The demo's "Move to category" has no hidden field: its schema gets one.
    await page.route(/\/admin\/r\/companies$/, async (route) => {
        const res = await route.fetch();
        await route.fulfill({ response: res, body: (await res.text()).replace(/ data-boot="[^"]*"/, '') });
    });
    await page.route('**/admin/api/schema', async (route) => {
        const res = await route.fetch();
        const schema = await res.json();
        const companies = schema.resources.find((r: { slug: string }) => r.slug === 'companies');
        companies.actions.find((a: { name: string }) => a.name === 'move').form.push({ name: 'version', type: 'hidden', label: 'Version', default: '7', rules: {} });
        await route.fulfill({ response: res, json: schema });
    });
    await page.goto('r/companies');
    await rows(page).first().getByRole('button', { name: 'Row actions' }).click();
    await page.getByRole('menuitem', { name: 'Move to category' }).click();
    const dialog = page.getByRole('dialog', { name: 'Move to category' });
    await expect(dialog.getByRole('button', { name: 'New category' })).toBeVisible();
    await expect(dialog.getByText('Version')).toHaveCount(0);
    const sent = page.waitForRequest('**/api/r/companies/actions/move');
    await dialog.getByRole('button', { name: 'Move to category' }).click();
    expect((await sent).postDataJSON().values.version).toBe('7');
});

// A phone on its side, or a page at 200%: the lines above the list took the
// whole window, and no row was to be seen or scrolled to.
test('a list can be read in a low window', async ({ page }) => {
    for (const size of [{ width: 640, height: 400 }, { width: 844, height: 390 }]) {
        await page.setViewportSize(size);
        await page.goto('r/companies');
        await expect(rows(page).first()).toBeAttached();
        await expect(page.getByRole('navigation', { name: 'Views' }).getByRole('button').first()).toBeVisible();
        await page.mouse.move(size.width / 2, size.height / 2);
        await page.mouse.wheel(0, 2000);
        await expect.poll(() => rows(page).evaluateAll((all) => all.filter((row) => {
            const { left, top, height } = row.getBoundingClientRect();
            return row.contains(document.elementFromPoint(left + 60, top + height / 2));
        }).length)).toBeGreaterThan(2);
    }
});
