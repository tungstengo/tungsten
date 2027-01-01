import { accounts, expect, newCompany, rows, signIn, test, toast, unique, type Page } from './panel';

// The panel's pages that are not a list or a record.

test.beforeEach(({ page }) => signIn(page, accounts.admin));

const menu = (page: Page) => page.getByRole('navigation', { name: 'Menu' });

test('builds a dashboard, shares it and deletes it', async ({ page, browser, baseURL }) => {
    const name = unique('Sales');
    await page.goto('dashboards');
    await page.getByPlaceholder('Name of a new dashboard').fill(name);
    await page.getByRole('button', { name: 'New dashboard' }).click();
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();

    const add = page.getByRole('button', { name: 'Add widget' });
    await add.click();
    const form = page.locator('form').filter({ has: page.getByLabel('Show as') });
    const records = form.getByLabel('Records').first(); // "All records" is an option of another
    await records.selectOption({ label: 'Companies' });
    await form.getByLabel('Title').fill('All of them');
    await form.getByRole('button', { name: 'Add widget' }).click();
    await expect(page.getByText('All of them').first()).toBeVisible();

    // A chart has to be told what to split by.
    await add.click();
    await records.selectOption({ label: 'Companies' });
    await form.getByLabel('Show as').selectOption('bar');
    await form.getByLabel('Title').fill('Where they are');
    await expect(form.getByRole('button', { name: 'Add widget' })).toBeDisabled();
    await form.getByLabel('Split by').selectOption({ label: 'City' });
    await form.getByRole('button', { name: 'Add widget' }).click();
    await expect(page.getByText('Where they are').first()).toBeVisible();

    // The order and the widgets outlive the page.
    const titles = page.getByText(/^(All of them|Where they are)$/);
    await page.getByRole('button', { name: 'Move up' }).nth(1).click();
    await expect.poll(async () => (await titles.allInnerTexts())[0]).toBe('Where they are');
    await page.getByRole('button', { name: 'Done' }).click();
    // Ticked once the server has saved it.
    await page.getByLabel('Share with everyone').click();
    await expect(page.getByLabel('Share with everyone')).toBeChecked();
    await page.reload();
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    await expect.poll(async () => (await titles.allInnerTexts())[0]).toBe('Where they are');
    await expect(page.getByLabel('Share with everyone')).toBeChecked();

    // Someone else sees it, and may not change it.
    const context = await browser.newContext({ baseURL, locale: 'en-US' });
    const other = await context.newPage();
    await signIn(other, accounts.viewer);
    await other.goto('dashboards');
    await other.getByRole('link', { name: new RegExp(name) }).click();
    await expect(other.getByText('Where they are').first()).toBeVisible();
    await expect(other.getByRole('button', { name: 'Edit' })).toHaveCount(0);
    await context.close();

    await page.getByRole('button', { name: 'Edit' }).click();
    await page.getByRole('button', { name: 'Remove widget' }).first().click();
    await expect(page.getByText('Where they are')).toHaveCount(0);
    page.once('dialog', (d) => d.accept());
    await page.getByRole('button', { name: 'Delete dashboard' }).click();
    await expect(page).toHaveURL(/dashboards$/);
    await expect(page.getByRole('link', { name: new RegExp(name) })).toHaveCount(0);
});

// counters makes a dashboard of its own with one number for each title and
// leaves it open for editing.
async function counters(page: Page, titles: string[]) {
    await page.goto('dashboards');
    await page.getByPlaceholder('Name of a new dashboard').fill(unique('Numbers'));
    await page.getByRole('button', { name: 'New dashboard' }).click();
    for (const title of titles) {
        await page.getByRole('button', { name: 'Add widget' }).click();
        const form = page.locator('form').filter({ has: page.getByLabel('Show as') });
        await form.getByLabel('Title').fill(title);
        await form.getByRole('button', { name: 'Add widget' }).click();
        await expect(page.getByText(title, { exact: true })).toBeVisible();
    }
}

test('a dashboard keeps each of two quick changes', async ({ page, problems }) => {
    await counters(page, ['First', 'Second', 'Third']);
    const remove = page.getByRole('button', { name: 'Remove widget' });
    // The server is slower than the user: it answers once both are made.
    let answer = () => {};
    const both = new Promise<void>((done) => (answer = done));
    let saved = 0;
    page.on('response', (res) => { if (res.request().method() === 'PATCH') saved++; });
    await page.route('**/api/dashboards/*', async (route) => {
        if (route.request().method() === 'PATCH') await both;
        return route.fallback();
    });
    await remove.nth(0).click();
    await expect(remove).toHaveCount(2);
    await remove.nth(1).click();
    await expect(remove).toHaveCount(1);
    answer();
    await expect.poll(() => saved).toBe(2);
    await page.reload();
    await expect(page.getByText('Second', { exact: true })).toBeVisible();
    await expect(page.getByText(/^(First|Third)$/)).toHaveCount(0);

    // A change that is refused is said, and the dashboard shows what is.
    await page.unroute('**/api/dashboards/*');
    await page.route('**/api/dashboards/*', (route) => route.request().method() === 'PATCH'
        ? route.fulfill({ status: 500, json: { message: 'Out of order.' } }) : route.fallback());
    await page.getByRole('button', { name: 'Edit' }).click();
    await remove.click();
    await toast(page, 'Out of order.');
    await expect(page.getByText('Second', { exact: true })).toBeVisible();
    problems.length = 0;
});

test('a dashboard that could not be made or deleted says so', async ({ page, problems }) => {
    // The message of a rule is the rule's own.
    await page.route('**/api/dashboards', (route) => route.request().method() === 'POST'
        ? route.fulfill({ status: 422, json: { message: 'The given data was invalid.', errors: { name: [{ rule: 'max_dashboards', value: 50 }] } } }) : route.fallback());
    await page.goto('dashboards');
    const name = unique('Kept');
    await page.getByPlaceholder('Name of a new dashboard').fill(name);
    await page.getByRole('button', { name: 'New dashboard' }).click();
    await toast(page, 'You have 50 dashboards, the most allowed. Delete one first.');
    await expect(page.getByPlaceholder('Name of a new dashboard')).toHaveValue(name);
    await page.unroute('**/api/dashboards');
    await page.getByRole('button', { name: 'New dashboard' }).click();
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();

    await page.route('**/api/dashboards/*', (route) => route.request().method() === 'DELETE'
        ? route.fulfill({ status: 500, json: { message: 'Out of order.' } }) : route.fallback());
    await page.getByRole('button', { name: 'Edit' }).click();
    page.once('dialog', (d) => d.accept());
    await page.getByRole('button', { name: 'Delete dashboard' }).click();
    await toast(page, 'Out of order.');
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    problems.length = 0;
});

test('a widget that failed is not told as one the user may not see', async ({ page }) => {
    await page.route('**/api/dashboards/*/data', async (route) => {
        const body = await (await route.fetch()).json();
        body.data.forEach((w: { id: string }, i: number) => { body.data[i] = { id: w.id, failed: true, denied: i === 1 }; });
        await route.fulfill({ json: body });
    });
    await counters(page, ['Broken', 'Hidden']);
    await expect(page.getByText('This part could not be loaded.')).toHaveCount(1);
    await expect(page.getByText('You may not see the records this widget is built from.')).toHaveCount(1);
});

test("a role's rights change what its users may do", async ({ page, browser, baseURL }) => {
    const context = await browser.newContext({ baseURL, locale: 'en-US' });
    const viewer = await context.newPage();
    await signIn(viewer, accounts.viewer);
    const mayAdd = async (may: boolean) => {
        await viewer.goto('r/amenities');
        await expect(rows(viewer).first()).toBeVisible();
        await expect(viewer.getByRole('link', { name: 'New amenity' })).toHaveCount(may ? 1 : 0);
    };
    const grant = async (on: boolean) => {
        await page.goto('roles');
        await page.getByRole('tab', { name: 'Viewer' }).click();
        await page.getByLabel('Amenities: Create').setChecked(on);
        await page.getByRole('button', { name: 'Save', exact: true }).click();
        await toast(page, 'Saved.');
    };
    await mayAdd(false);
    await grant(true);
    await mayAdd(true);
    await grant(false);
    await mayAdd(false);
    await context.close();
});

// A page open since before someone took a right away gave it back with its
// next save.
test('an old roles page gives no right back', async ({ page, context }) => {
    const old = await context.newPage();
    const may = (p: Page, what: string) => p.getByLabel(`Amenities: ${what}`);
    const save = (p: Page) => p.getByRole('button', { name: 'Save', exact: true }).click();
    for (const p of [page, old]) {
        await p.goto('roles');
        await p.getByRole('tab', { name: 'Viewer' }).click();
        await expect(may(p, 'View')).toBeChecked();
    }
    await may(page, 'View').uncheck();
    await save(page);
    await toast(page, 'Saved.');

    await may(old, 'Create').check();
    await save(old);
    await expect(old.getByRole('alert')).toContainText('Someone changed the roles after you opened this page.');
    await expect(may(old, 'View')).not.toBeChecked();
    await expect(may(old, 'Create')).not.toBeChecked();
    // What it shows now can be changed and saved.
    await may(old, 'View').check();
    await save(old);
    await toast(old, 'Saved.');
    await page.reload();
    await page.getByRole('tab', { name: 'Viewer' }).click();
    await expect(may(page, 'View')).toBeChecked();
});

test('a setting in several languages is edited in each', async ({ page }) => {
    // The page carries the schema; without it the panel asks for it.
    await page.route(/\/admin\/settings$/, async (route) => {
        const res = await route.fetch();
        await route.fulfill({ response: res, body: (await res.text()).replace(/ data-boot="[^"]*"/, '') });
    });
    await page.route('**/api/schema', async (route) => {
        const res = await route.fetch();
        await route.fulfill({ response: res, json: { ...(await res.json()), locales: ['en', 'tr'] } });
    });
    await page.route('**/api/settings', async (route) => {
        if (route.request().method() !== 'GET') return route.fulfill({ json: { saved: true } });
        const res = await route.fetch();
        const body = await res.json();
        body.form.find((f: { name: string }) => f.name === 'site_name').translatable = true;
        body.data.site_name = { en: 'Mug', tr: 'Kupa' };
        await route.fulfill({ response: res, json: body });
    });
    await page.goto('settings');
    const name = page.locator('#field-site_name');
    await expect(name).toHaveValue('Mug');
    await page.getByRole('radio', { name: 'tr' }).click();
    await expect(name).toHaveValue('Kupa');
    await name.fill('Fincan');
    const sent = page.waitForRequest((r) => r.url().endsWith('/api/settings') && r.method() === 'PATCH');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    expect((await sent).postDataJSON().site_name).toEqual({ en: 'Mug', tr: 'Fincan' });
});

test('settings: a field that shows only when needed, kept after a reload', async ({ page }) => {
    await page.goto('settings');
    const maintenance = page.locator('#field-maintenance');
    const notice = page.locator('#field-maintenance_notice');
    const save = page.getByRole('button', { name: 'Save', exact: true });
    await expect(notice).toHaveCount(0);
    await maintenance.click();
    await save.click();
    await expect(page.getByText('This field is required.')).toBeVisible();
    await notice.fill('Back at noon.');
    await save.click();
    await toast(page, 'Saved.');
    await page.reload();
    await expect(notice).toHaveValue('Back at noon.');
    await maintenance.click();
    await save.click();
    await toast(page, 'Saved.');
    await page.reload();
    await expect(maintenance).toHaveAttribute('aria-checked', 'false');
});

// What a check says is the point of the page: it was cut after some fifty
// letters, and so was the line under a number.
test('a long text on a page is read whole', async ({ page }) => {
    const reason = 'APP_DEBUG is on: errors show the code and its settings to visitors; APP_URL is http: links in emails and the cookie are not secure; the queue keeps its jobs in memory';
    await page.route(/\/api\/pages\/health$/, async (route) => {
        const res = await route.fetch();
        const body = await res.json();
        for (const block of body.blocks ?? body.data?.blocks ?? []) {
            if (block.rows?.[0]?.detail !== undefined) block.rows[0].detail = reason;
            for (const w of block.widgets ?? []) if (w.data?.hint) w.data.hint = 'of 6, 1 failing, 2 with a warning and one that has not answered yet';
        }
        await route.fulfill({ response: res, json: body });
    });
    await page.goto('p/health');
    for (const text of [reason, 'of 6, 1 failing, 2 with a warning and one that has not answered yet']) {
        const line = page.getByText(text).first();
        await expect(line).toBeVisible();
        expect(await line.evaluate((e) => e.scrollWidth <= e.clientWidth + 1 && e.scrollHeight <= e.clientHeight + 1 || getComputedStyle(e).display === 'inline')).toBe(true);
    }
});

test("a page's form asks before it runs", async ({ page }) => {
    await page.goto('p/reports');
    await expect(page.getByRole('heading', { name: 'By city' })).toBeVisible();
    const city = page.locator('#field-from');
    const to = page.locator('#field-to');
    const run = page.getByRole('button', { name: 'Rename' });
    await run.click();
    await expect(page.getByText('This field is required.')).toHaveCount(2);

    // To its own name, so that the other tests find their cities.
    await city.selectOption('Vienna');
    await to.fill('Vienna');
    await run.click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('This changes every company in this city. Continue?');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(to).toHaveValue('Vienna');
    await run.click();
    await dialog.getByRole('button', { name: 'Rename' }).click();
    await toast(page, /Renamed “Vienna” to “Vienna” on \d+ compan/);

    // What it reveals is read before the browser goes on.
    await page.route('**/api/pages/reports/forms/rename_city', (route) => route.fulfill({ json: { message: '', redirect: '/admin/r/companies', reveal: 'tgk_page' } }));
    await city.selectOption('Vienna');
    await to.fill('Vienna');
    await run.click();
    await dialog.getByRole('button', { name: 'Rename' }).click();
    const once = page.getByRole('dialog', { name: 'Copy this now' });
    await expect(once.getByRole('textbox')).toHaveValue('tgk_page');
    await expect(page).toHaveURL(/p\/reports/);
    await once.getByRole('button', { name: 'Close' }).click();
    await expect(page).toHaveURL(/r\/companies/);
});

test('notifications lead to what they are about and stay read', async ({ page }) => {
    const bell = page.getByRole('button', { name: /^Notifications/ }).first();
    await expect(bell).toHaveAccessibleName(/unread/);
    await bell.click();
    await page.getByRole('button', { name: /Some companies have no logo/ }).click();
    await expect(page).toHaveURL(/tab=no_logo/);
    await bell.click();
    await page.getByRole('button', { name: 'Mark all read' }).click();
    await expect(bell).toHaveAccessibleName('Notifications');
    await page.reload();
    await expect(bell).toHaveAccessibleName('Notifications');
});

test('the activity page names who changed what', async ({ page }) => {
    const name = unique('Logged');
    const url = await newCompany(page, name);
    await page.goto(`${url}/edit`);
    await page.locator('#field-city').selectOption('Prague');
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await toast(page, 'Saved.');

    const history = page.locator('section').filter({ has: page.getByRole('heading', { name: 'History' }) });
    await expect(history).toContainText(/Alice Admin \(you\)[\s\S]*updated/);
    await expect(history).toContainText(/London[\s\S]*Prague/);

    await menu(page).getByRole('link', { name: 'Activity' }).click();
    const latest = page.locator('main ol li').first();
    await expect(latest).toContainText(/Alice Admin[\s\S]*updated/);
    await latest.getByRole('link', { name: new RegExp(name) }).click();
    await expect(page).toHaveURL(url);
});

test('numbers that do not load say so, and load again', async ({ page }) => {
    const widgets = '**/api/widgets';
    await page.route(widgets, (route) => route.fulfill({ status: 429, json: { message: 'Too Many Attempts.' } }));
    await page.goto('');
    await expect(page.getByRole('alert')).toContainText('This part could not be loaded.');
    await expect(page.getByRole('heading', { name: 'Companies', exact: true })).toBeVisible();
    await page.unroute(widgets);
    await page.getByRole('button', { name: 'Try again' }).click();
    await expect(page.getByRole('heading', { name: 'Companies by city' })).toBeVisible();
    await expect(page.getByRole('alert')).toHaveCount(0);
});

test('a widget that failed says so in its place, beside the others', async ({ page }) => {
    await page.route('**/api/widgets', (route) => route.fulfill({ json: { widgets: [
        { type: 'stat', label: 'Orders', data: { value: 12 } },
        { type: 'stat', label: 'Open amount', data: null, failed: true },
        { type: 'line', label: 'Sales by week', description: 'Without tax', data: null, failed: true },
        { type: 'custom', label: '', component: 'nothing', data: null, failed: true },
    ] } }));
    await page.goto('');
    const card = (name: string) => page.locator('main section').filter({ has: page.getByRole('heading', { name, exact: true }) });
    await expect(card('Orders')).toContainText('12');
    await expect(card('Open amount')).toContainText('This part could not be loaded.');
    await expect(card('Sales by week')).toContainText('Without tax');
    await expect(card('Sales by week')).toContainText('This part could not be loaded.');
    await expect(page.getByText('This part could not be loaded.')).toHaveCount(3);
});

test('a bar chart of names writes every one, aslant when they do not fit', async ({ page }) => {
    const labels = ['Amsterdam', 'Berlin', 'Lisbon', 'London', 'Madrid', 'Paris', 'Prague', 'Vienna', 'Copenhagen', 'Barcelona'];
    await page.route('**/api/widgets', (route) => route.fulfill({ json: { widgets: [{ type: 'bar', label: 'By city', half: true, data: { labels, values: [5, 4, 3, 2, 2, 1, 1, 1, 1, 1] } }] } }));
    await page.goto('');
    const svg = page.locator('section').filter({ has: page.getByRole('heading', { name: 'By city' }) }).locator('svg');
    await expect(svg.locator('text[transform]')).toHaveText(labels);
    // Counts step by whole numbers: no 0.5 on the axis.
    await expect(svg.locator('text', { hasText: /\./ })).toHaveCount(0);
});

test('a panel without resources welcomes and points to the Quick start', async ({ page }) => {
    await page.route('**/api/schema', async (route) => {
        const schema = await (await route.fetch()).json();
        await route.fulfill({ json: { ...schema, resources: [] } });
    });
    // Without the schema the page carries, the panel asks for it.
    await page.route((url) => url.pathname.replace(/\/$/, '').endsWith('/admin'), async (route) => {
        const html = await (await route.fetch()).text();
        await route.fulfill({ body: html.replace(/ data-boot="[^"]*"/, ''), contentType: 'text/html' });
    });
    await page.goto('');
    await expect(page.getByRole('heading', { name: 'Your panel is ready' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Open the Quick start' })).toHaveAttribute('href', 'https://tungstengo.com/docs/quick-start/');
});

test('a chart of several series names them, and reads each out', async ({ page }) => {
    const series = [{ name: 'This year', values: [120, 340, 260] }, { name: 'Last year', values: [90, 300, 310] }];
    const chart = (type: string, label: string) => ({ type, label, data: { labels: ['Jan', 'Feb', 'Mar'], values: [], series }, currency: 'EUR' });
    await page.route('**/api/widgets', (route) => route.fulfill({ json: { widgets: [chart('line', 'Nights sold, by year'), chart('bar', 'Nights sold, side by side')] } }));
    await page.goto('');
    for (const name of ['Nights sold, by year', 'Nights sold, side by side']) {
        const card = page.locator('section').filter({ has: page.getByRole('heading', { name }) });
        await expect(card.getByRole('listitem')).toHaveText(['This year', 'Last year']);
        // Each series in its own colour, in the fixed order: the colours are
        // in the built CSS, not only named.
        const painted = await card.locator('svg path[stroke^="var(--color-series"], svg path[fill^="var(--color-series"]').evaluateAll((paths) =>
            [...new Set(paths.map((p) => { const s = getComputedStyle(p); return p.getAttribute('stroke') ? s.stroke : s.fill; }))]);
        expect(painted).toHaveLength(2);
        for (const colour of painted) expect(colour).toMatch(/^rgb/);
        const swatches = await card.getByRole('listitem').locator('span').evaluateAll((s) => s.map((e) => getComputedStyle(e).backgroundColor));
        expect(swatches).toEqual(painted);
        const table = card.locator('table');
        await expect(table.locator('thead th')).toHaveText(['This year', 'Last year']);
        await expect(table.locator('tbody tr').nth(1)).toContainText('€3.40');
        await expect(table.locator('tbody tr').nth(1)).toContainText('€3.00');
    }
    // Hovering February reads out both years.
    const bars = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Nights sold, side by side' }) });
    const box = (await bars.locator('svg').boundingBox())!;
    await page.mouse.move(box.x + box.width / 2 + 10, box.y + box.height / 2);
    const tip = bars.locator('dl');
    await expect(tip).toContainText('This year');
    await expect(tip).toContainText('€3.40');
    await expect(tip).toContainText('Last year');
    await expect(tip).toContainText('€3.00');
});

test('a wide widget stays in its card on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 800 });
    await page.goto('');
    const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Publishing status' }) });
    await expect(card).toBeVisible();
    // An app's own component as wide as a room chart.
    await card.locator('.mt-4').evaluate((el) => {
        const wide = document.createElement('div');
        wide.style.width = '2000px';
        wide.style.height = '10px';
        el.firstElementChild!.append(wide);
    });
    const box = (await card.boundingBox())!;
    expect(box.x + box.width).toBeLessThanOrEqual(375);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
});

test('a page form picks a record', async ({ page }) => {
    const name = unique('Picked');
    await newCompany(page, name);
    await page.goto('p/reports');
    const form = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Publish a company' }) });
    await form.getByRole('button', { name: 'Company' }).click();
    await form.getByRole('combobox', { name: 'Search' }).fill(name);
    await form.getByRole('option', { name }).click();
    await form.getByRole('button', { name: 'Publish', exact: true }).click();
    await toast(page, `Published ${name}.`);
    await page.goto(`r/companies?search=${encodeURIComponent(name)}`);
    await expect(rows(page).getByRole('switch')).toHaveAttribute('aria-checked', 'true');
});

test("a page form's list of choices reaches past the bottom of its card", async ({ page }) => {
    // Tall enough for the whole page: scrolling to the list would scroll it inside a card that clips it.
    await page.setViewportSize({ width: 1280, height: 2000 });
    await page.goto('p/reports');
    const form = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Publish a company' }) });
    await form.getByRole('button', { name: 'Company' }).click();
    const list = form.getByRole('listbox', { name: 'Company' });
    await expect(list.getByRole('option').first()).toBeVisible();
    const card = (await form.boundingBox())!;
    const box = (await list.boundingBox())!;
    expect(box.y + box.height).toBeGreaterThan(card.y + card.height);
    // The card used to clip it: below its edge the page under it took the click.
    const bottom = { x: box.x + box.width / 2, y: box.y + box.height - 4 };
    expect(await page.evaluate(({ x, y }) => !!document.elementFromPoint(x, y)?.closest('[role=listbox]'), bottom)).toBe(true);
});

test('an address that leads nowhere says so', async ({ page, browser, baseURL }) => {
    await page.goto('r/nothing-here');
    await expect(page.getByText('This page does not exist.')).toBeVisible();
    // Not the dashboard under an address that is not its own.
    await page.goto('never-here');
    await expect(page.getByText('This page does not exist.')).toBeVisible();
    await page.getByRole('link', { name: 'Go to the dashboard' }).click();
    await expect(page).toHaveURL(/\/admin$/);
    // A record that is gone is not an error to retry.
    await page.goto('r/companies/999999');
    await expect(page.getByText('This is not here: it may have been deleted, or the address is wrong.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(0);
    // Its list, also in a tab with no history to go back to.
    await page.getByRole('link', { name: 'Back to the list' }).click();
    await expect(page).toHaveURL(/\/admin\/r\/companies$/);
    // A page of the panel's own that this role does not have.
    const context = await browser.newContext({ baseURL, locale: 'en-US' });
    const viewer = await context.newPage();
    await signIn(viewer, accounts.viewer);
    await viewer.goto('roles');
    await expect(viewer.getByText('This page does not exist.')).toBeVisible();
    await context.close();
});

test('the activity page holds the settings', async ({ page }) => {
    await page.goto('settings');
    await page.locator('#field-site_name').fill(unique('Directory'));
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await toast(page, 'Saved.');
    await menu(page).getByRole('link', { name: 'Activity' }).click();
    const entry = page.locator('main ol li').filter({ hasText: 'changed the settings' }).first();
    await entry.getByRole('link', { name: 'Settings' }).click();
    await expect(page.locator('#field-site_name')).toBeVisible();
});

// The log is walked by its arrows: no page number tells how much of it is
// about records this user may not open.
test('the activity page goes back in time and forward again', async ({ page }) => {
    const entry = (id: number) => ({ id, resource: '@account', record_id: '', title: null, action: 'profile', user_name: `User ${id}`, created_at: '2026-12-01T10:00:00Z' });
    await page.route('**/api/activity**', (route) => {
        const before = new URL(route.request().url()).searchParams.get('before');
        return route.fulfill({ json: before === '8' ? { data: [entry(7)], next: null } : { data: [entry(9), entry(8)], next: 8 } });
    });
    await page.goto('activity');
    const older = page.getByRole('button', { name: 'Next' });
    const newer = page.getByRole('button', { name: 'Previous' });
    await expect(page.getByText('User 9')).toBeVisible();
    await expect(newer).toBeDisabled();
    await older.click();
    await expect(page.getByText('User 7')).toBeVisible();
    await expect(older).toBeDisabled();
    await newer.click();
    await expect(page.getByText('User 9')).toBeVisible();
});

test('the calendar shows records by month, week and list, each a link to its record', async ({ page }) => {
    await page.goto('p/calendar');
    const views = page.getByRole('group', { name: 'View' });
    await views.getByRole('button', { name: 'Month' }).click();
    await expect(views.getByRole('button', { name: 'Month' })).toHaveAttribute('aria-pressed', 'true');
    // The companies were added over the last weeks: this month has some.
    await expect(page.locator('a[data-event]').first()).toBeVisible();
    const title = page.locator('h2[aria-live]');
    const month = await title.textContent();
    await page.getByRole('button', { name: 'Previous' }).click();
    await expect(title).not.toHaveText(month!);
    await page.getByRole('button', { name: 'Today' }).click();
    await expect(title).toHaveText(month!);

    // Added on a day: no form takes that day, so no day offers a new one.
    await expect(page.getByRole('link', { name: /^New record on/ })).toHaveCount(0);

    await views.getByRole('button', { name: 'List' }).click();
    const first = page.locator('a[data-event]').first();
    const name = (await first.textContent())!.trim();
    await first.click();
    await expect(page).toHaveURL(/\/admin\/r\/companies\/\d+$/);
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(name);
});

// Only a record's form, the settings and the profile asked.
test('roles and the forms of pages and actions ask before they are left', async ({ page }) => {
    const activity = page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: 'Activity' });
    // stays tries to leave, says no and expects to have been asked once.
    const stays = async (leave: () => Promise<void>) => {
        const asked = page.waitForEvent('dialog', { timeout: 5_000 });
        const left = leave();
        const question = await asked;
        expect(question.message()).toContain('You have unsaved changes.');
        await question.dismiss();
        await left;
    };
    await page.goto('roles');
    await page.getByRole('tab', { name: 'Viewer' }).click();
    const create = page.getByLabel('Amenities: Create');
    await create.check();
    await stays(() => activity.click());
    await expect(create).toBeChecked();
    // Ticked back, there is nothing to ask about.
    await create.uncheck();
    await activity.click();
    await expect(page).toHaveURL(/activity$/);

    await page.goto('p/reports');
    const to = page.locator('#field-to');
    await to.fill('Graz');
    await stays(() => activity.click());
    await expect(to).toHaveValue('Graz');
    // What was run is no longer unsaved, and a redirect is not asked about.
    await page.route('**/api/pages/reports/forms/rename_city', (route) => route.fulfill({ json: { message: '', redirect: '/admin/r/companies' } }));
    await page.locator('#field-from').selectOption('Vienna');
    await page.getByRole('button', { name: 'Rename' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Rename' }).click();
    await expect(page).toHaveURL(/r\/companies$/);

    await page.goto('r/companies');
    await rows(page).first().getByRole('button', { name: /^Row actions/ }).click();
    await page.getByRole('menuitem', { name: 'Move to category' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('switch').click();
    await stays(() => page.keyboard.press('Escape'));
    await stays(() => dialog.getByRole('button', { name: 'Cancel' }).click());
    page.once('dialog', (d) => d.accept());
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
});
