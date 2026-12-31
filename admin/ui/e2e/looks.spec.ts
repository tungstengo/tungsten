import { accounts, expect, newCompany, rows, signIn, test, unique } from './panel';

// What a list and a page look like and how their small parts answer: links
// to related records, hints, long names, themes and components of an app.

test.beforeEach(async ({ page }) => signIn(page, accounts.admin));

test("a related record's name leads to it, from the list and from the record", async ({ page }) => {
    await page.goto('r/companies');
    const link = rows(page).first().locator('a[href*="/r/categories/"]');
    const name = await link.innerText();
    await link.click();
    await expect(page).toHaveURL(/\/r\/categories\/\d+$/);
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();

    await page.goBack();
    await rows(page).first().locator('a[href*="/r/companies/"]').click();
    await expect(page).toHaveURL(/\/r\/companies\/\d+$/);
    await page.locator('main dl a[href*="/r/categories/"]').click();
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
});

test('a click with Ctrl opens a record beside the list, which stays', async ({ page, context }) => {
    await page.goto('r/companies');
    for (const slug of ['companies', 'categories']) {
        const opened = context.waitForEvent('page');
        await rows(page).first().locator(`a[href*="/r/${slug}/"]`).click({ modifiers: ['ControlOrMeta'] });
        const beside = await opened;
        await expect(beside).toHaveURL(new RegExp(`/r/${slug}/\\d+$`));
        await beside.close();
        await expect(page).toHaveURL(/\/r\/companies$/);
    }
});

test("a column's help opens beside its header", async ({ page }) => {
    await page.goto('r/companies');
    const words = page.locator('[popover]', { hasText: 'Everyone on the payroll' });
    const mark = page.getByRole('button', { name: 'Employees: Everyone on the payroll, part-time included.' });
    await expect(words).toBeHidden();
    await mark.focus();
    await page.keyboard.press('Enter');
    await expect(words).toBeVisible();
    const at = (await mark.boundingBox())!;
    const box = (await words.boundingBox())!;
    expect(box.y).toBeGreaterThan(at.y);
    expect(box.x + box.width).toBeLessThanOrEqual(page.viewportSize()!.width);
    await page.keyboard.press('Escape');
    await expect(words).toBeHidden();
    // The header still sorts by its own button.
    await page.getByRole('button', { name: 'Sort by Employees' }).click();
    await expect(page).toHaveURL(/sort=/);
});

test('a long name is cut in the list and whole on its page', async ({ page }) => {
    const name = unique('The Honourable Company of Bakers, Millers, Brewers and Keepers of the Old Market Hall on the River');
    await newCompany(page, name);
    await page.goto(`r/companies?search=${encodeURIComponent(name.slice(-8))}`);
    const text = rows(page).first().locator('a bdi').first();
    await expect(text).toHaveAttribute('title', name);
    expect(await text.evaluate((e) => [e.scrollWidth > e.clientWidth, getComputedStyle(e).textOverflow])).toEqual([true, 'ellipsis']);
    expect((await text.boundingBox())!.width).toBeLessThanOrEqual(384);
});

test('themes reach the shadows, a part of the page and the inputs', async ({ page }) => {
    await page.goto('r/companies');
    // Asked until it holds: a colour takes a moment to turn.
    const look = (selector: string, property: string) =>
        page.locator(selector).first().evaluate((e, p) => getComputedStyle(e).getPropertyValue(p), property);
    const mode = (theme: string, name: string) =>
        page.evaluate(([t, m]) => Object.assign(document.documentElement.dataset, { theme: t, mode: m }), [theme, name]);

    await mode('classic', 'light');
    await expect.poll(() => look('.adm-card', 'box-shadow')).toContain('rgba(28, 27, 25, 0.04)');
    await mode('classic', 'dark');
    await expect.poll(() => look('.adm-card', 'box-shadow')).toContain('rgba(0, 0, 0, 0.3)');
    await mode('slate', 'light');
    await expect.poll(() => look('.adm-card', 'box-shadow')).not.toContain('rgba(28, 27, 25');

    // The dark menu of the docs: the panel's own colours turn in it too.
    await mode('classic', 'light');
    const item = '.adm-menu a:not([aria-current])';
    await expect.poll(() => look(item, 'color')).toBe('rgb(98, 94, 86)');
    await page.locator('.adm-sidebar').evaluate((e) => (e.style.colorScheme = 'dark'));
    await expect.poll(() => look(item, 'color')).toBe('rgb(170, 165, 156)');
    // And a card takes a text colour of its own.
    await page.locator('.adm-card').first().evaluate((e) => e.style.setProperty('--color-ink', 'rgb(1, 2, 3)'));
    await expect.poll(() => look('main .adm-table td', 'color')).toBe('rgb(1, 2, 3)');

    await mode('contrast', 'light');
    const search = page.getByRole('searchbox').first();
    await search.focus();
    await expect.poll(() => search.evaluate((e) => getComputedStyle(e).boxShadow)).toContain('0px 0px 0px 3px');
});

test('a phone number is typed left to right in Arabic, and a name as it is written', async ({ page }) => {
    const url = await newCompany(page, unique('Plain'));
    await page.evaluate(() => localStorage.setItem('admin:locale', 'ar'));
    await page.goto(`${url}/edit`);
    await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
    const direction = (id: string) => page.locator(id).evaluate((e) => getComputedStyle(e).direction);
    expect(await direction('#field-phone')).toBe('ltr');
    await page.locator('#field-name').fill('مخبز');
    expect(await direction('#field-name')).toBe('rtl');
    await page.evaluate(() => localStorage.removeItem('admin:locale'));
});

test('an app component that is missing or fails is named once', async ({ page, problems }) => {
    const said: string[] = [];
    page.on('console', (m) => {
        if (/component/.test(m.text())) said.push(m.text());
    });
    const script = (body: string) => page.route(/\/js\/admin\.js/, (route) => route.fulfill({ contentType: 'text/javascript', body }));
    const cells = rows(page).locator('td').filter({ hasText: /^\d+$/ });

    // By their number of employees: the newest are other tests' companies,
    // which say none, and enough of them fill the first page.
    await script('');
    await page.goto('r/companies?sort=-employees');
    await expect(cells.first()).toBeVisible();
    await expect.poll(() => said, { timeout: 10_000 }).toEqual(['admin: no column component is registered as "headcount"; showing the built-in one instead']);

    said.length = 0;
    await page.unroute(/\/js\/admin\.js/);
    await script("window.Admin.register('column', 'headcount', () => { throw new Error('broken on purpose'); });");
    await page.reload();
    await expect(cells.first()).toBeVisible();
    expect(await rows(page).count()).toBeGreaterThan(5);
    await page.waitForTimeout(500);
    expect(said).toHaveLength(1);
    expect(said[0]).toContain('component "headcount" failed');
    // Said on purpose; nothing else was.
    problems.splice(0, problems.length, ...problems.filter((p) => !/component "headcount" failed/.test(p)));
});

// Its first picture leads the page; the others were nowhere on it.
test('a record whose first picture column holds several shows them all', async ({ page }) => {
    const pictures = '["a.png","b.png"]';
    const labels = { photos: { 'a.png': '/icon-a.png', 'b.png': '/icon-b.png' } };
    await page.route('**/icon-?.png', (route) => route.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg"/>' }));
    await page.goto('r/companies');
    const href = await rows(page).first().getByRole('link').first().getAttribute('href');
    await page.route('**/api/view/companies/*', async (route) => {
        const answer = await route.fetch();
        const body = await answer.json();
        const columns = body.columns.filter((c: { name: string }) => c.name !== 'logo');
        await route.fulfill({ response: answer, json: { ...body, columns, data: { ...body.data, photos: pictures }, labels: { ...body.labels, ...labels } } });
    });
    await page.goto(href!);
    const main = page.getByRole('main');
    await expect(main.locator('header img')).toHaveAttribute('src', '/icon-a.png');
    await expect(main.locator('dd img')).toHaveCount(2);
});
