import { deflateSync } from 'node:zlib';

import { type Route } from '@playwright/test';

import { accounts, expect, newCompany, pick, rows, signIn, test, toast, unique, type Page } from './panel';

test.beforeEach(({ page }) => signIn(page, accounts.admin));

const tab = (page: Page, name: string) => page.getByRole('tab', { name: new RegExp(`^${name}`) });
const save = (page: Page) => page.getByRole('button', { name: 'Save', exact: true }).click();
// field is an input by its name; a repeater's are like "branches.0.city".
const field = (page: Page, name: string) => page.locator(`[id="field-${name}"]`);
const errorOf = (page: Page, name: string) => page.locator(`[id="field-${name}-error"]`);
// shown is a value on the record's page, under its label.
const shown = (page: Page, label: string) => page.locator('dl > div').filter({ has: page.locator('dt', { hasText: new RegExp(`^${label}$`) }) }).locator('dd').first();

// png is a picture of one colour, made here so that no file is needed.
function png(size: number): Buffer {
    const table = Array.from({ length: 256 }, (_, n) => {
        for (let k = 0; k < 8; k++) n = n & 1 ? 0xedb88320 ^ (n >>> 1) : n >>> 1;
        return n;
    });
    const chunk = (type: string, data: Buffer) => {
        const body = Buffer.concat([Buffer.from(type), data]);
        let crc = ~0;
        for (const b of body) crc = table[(crc ^ b) & 0xff] ^ (crc >>> 8);
        const out = Buffer.alloc(body.length + 8);
        out.writeUInt32BE(data.length, 0);
        body.copy(out, 4);
        out.writeUInt32BE(~crc >>> 0, body.length + 4);
        return out;
    };
    const head = Buffer.alloc(13);
    head.writeUInt32BE(size, 0);
    head.writeUInt32BE(size, 4);
    head.set([8, 2, 0, 0, 0], 8);
    const line = Buffer.concat([Buffer.from([0]), Buffer.alloc(size * 3, 120)]);
    return Buffer.concat([
        Buffer.from([0x89, 0x50, 0x4e, 0x47, 13, 10, 26, 10]),
        chunk('IHDR', head),
        chunk('IDAT', deflateSync(Buffer.concat(Array(size).fill(line)))),
        chunk('IEND', Buffer.alloc(0)),
    ]);
}
const picture = (name: string, size = 32) => ({ name, mimeType: 'image/png', buffer: png(size) });

// held has the page's requests to url wait until the returned function is
// called.
async function held(page: Page, url: RegExp, method = 'POST', answer: (route: Route) => Promise<void> = (route) => route.continue()) {
    let go = () => {};
    const gate = new Promise<void>((resolve) => (go = resolve));
    await page.route(url, async (route) => {
        if (route.request().method() !== method) return route.fallback();
        await gate;
        await answer(route);
    });
    return go;
}

test('every kind of field keeps what was entered', async ({ page }) => {
    test.slow();
    const name = unique('Every field');
    await page.goto('r/companies/create');
    await field(page, 'name').fill(name);
    await pick(page, 'Category', 'Restaurant');
    await field(page, 'city').selectOption('Lisbon');

    await tab(page, 'Contact and media').click();
    await field(page, 'phone').fill('+351 21 555 0142');
    await page.getByText('$$', { exact: true }).click();
    await page.locator('input[type=file]').first().setInputFiles(picture('logo.png'));
    await expect(page.getByRole('button', { name: 'Change', exact: true })).toBeVisible();
    await field(page, 'photos').locator('input[type=file]').setInputFiles([picture('a.png', 31), picture('b.png', 33)]);
    await expect(page.getByText('2 of 8 images')).toBeVisible();
    await page.getByRole('button', { name: 'Remove image 2' }).click();
    await expect(page.getByText('1 of 8 images')).toBeVisible();

    // Branches: two, put the other way round.
    await page.getByRole('button', { name: 'Add branch' }).click();
    await field(page, 'branches.0.name').fill('Harbour');
    await field(page, 'branches.0.city').selectOption('Lisbon');
    await page.getByRole('button', { name: 'Add branch' }).click();
    await field(page, 'branches.1.name').fill('Old town');
    await field(page, 'branches.1.city').selectOption('Madrid');
    await page.getByRole('button', { name: 'Move up' }).nth(1).click();
    await expect(field(page, 'branches.0.name')).toHaveValue('Old town');

    await tab(page, 'Service').click();
    await expect(field(page, 'delivery_km')).toHaveCount(0);
    await field(page, 'delivery').click();
    await field(page, 'delivery_km').fill('7');
    await field(page, 'min_order').fill('12.50');
    await field(page, 'opens_at').fill('08:30');
    await page.getByLabel('Card', { exact: true }).check();
    await page.getByLabel('Invoice').check();
    await page.getByLabel('Hours 1', { exact: true }).fill('09:00–17:00');

    await tab(page, 'Marketing').click();
    await field(page, 'amenities').click();
    const amenity = page.getByRole('option').first();
    const amenityName = (await amenity.innerText()).trim();
    await amenity.click();
    await page.keyboard.press('Escape');
    await field(page, 'tags').fill('terrace');
    await field(page, 'tags').press('Enter');
    await field(page, 'tags').pressSequentially('vegan,');
    await field(page, 'description').fill('## About\n\n**Fresh** every day.');
    await page.getByRole('tab', { name: 'Preview' }).click();
    await expect(page.getByRole('heading', { name: 'About' })).toBeVisible();
    await page.getByRole('tab', { name: 'Write' }).click();
    await page.getByRole('textbox', { name: 'Special offer' }).click();
    await page.getByRole('toolbar', { name: 'Formatting' }).getByRole('button', { name: 'Bold' }).click();
    await page.keyboard.type('Two for one');

    await save(page);
    await toast(page, 'Created.');
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    await expect(shown(page, 'City')).toHaveText('Lisbon');
    await expect(shown(page, 'Category')).toHaveText('Restaurant');
    await expect(shown(page, 'Phone')).toContainText('+351 21 555 0142');
    await expect(shown(page, 'Price level')).toContainText('$$');
    await expect(shown(page, 'Minimum order')).toContainText('€12.50');
    await expect(shown(page, 'Opens at')).toContainText('08:30');
    await expect(shown(page, 'Payment methods')).toContainText(/Card[\s\S]*Invoice/);
    await expect(shown(page, 'Opening hours')).toContainText('09:00–17:00');
    await expect(shown(page, 'Branches')).toContainText(/Old town[\s\S]*Harbour/);
    await expect(shown(page, 'Amenities')).toContainText(amenityName);
    await expect(shown(page, 'Tags')).toContainText(/terrace[\s\S]*vegan/);
    await expect(shown(page, 'Special offer').locator('b, strong')).toHaveText('Two for one');
    await expect(shown(page, 'Description').locator('strong')).toHaveText('Fresh');

    // The photo opens large, and Escape closes it.
    await shown(page, 'Photos').locator('a, button').first().click();
    const original = page.getByRole('link', { name: 'Open original' });
    await expect(original).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(original).toBeHidden();

    // Saved again untouched, nothing is lost on the way through the form.
    // All but how long ago it was added, which moves on.
    const values = async () => (await page.locator('dl').allInnerTexts()).join('\n').replace(/\bnow\b|\d+ \w+ ago/g, '');
    const before = await values();
    await page.goto(`${page.url()}/edit`);
    await expect(field(page, 'name')).toHaveValue(name);
    await save(page);
    await toast(page, 'Saved.');
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    await expect.poll(values).toBe(before);
});

test('a missing field opens its tab and marks it', async ({ page }) => {
    await page.goto('r/companies/create');
    await field(page, 'name').fill('Half done');
    await pick(page, 'Category', 'Café');
    await save(page);
    await expect(page.getByRole('alert')).toContainText('Check the highlighted fields.');
    await expect(tab(page, 'Contact and media')).toHaveAttribute('aria-selected', 'true');
    await expect(tab(page, 'Contact and media').getByLabel('1 error')).toBeVisible();
    await expect(errorOf(page, 'phone')).toHaveText('This field is required.');
    // What was typed on the other tab is still there.
    await tab(page, 'General').click();
    await expect(field(page, 'name')).toHaveValue('Half done');

    // Fixing the last error keeps the banner's place, so Save does not move
    // up under the pointer: it says all is fixed until the next save.
    await tab(page, 'Contact and media').click();
    const banner = page.locator('form > p').first();
    const before = await banner.boundingBox();
    await field(page, 'phone').fill('+44 20 7946 0000');
    await expect(banner).toHaveText('All fixed: save when ready.');
    expect((await banner.boundingBox())?.height).toBe(before?.height);
});

test('a record picker works from the keyboard', async ({ page }) => {
    await page.goto('r/companies/create');
    const picker = page.getByRole('button', { name: 'Category' });
    await picker.focus();
    await page.keyboard.press('ArrowDown');
    const search = page.getByRole('combobox', { name: 'Search' });
    await expect(search).toBeFocused();
    await search.fill('caf');
    await expect(page.getByRole('option', { name: 'Café', exact: true })).toBeVisible();
    await page.keyboard.press('Enter');
    await expect(picker).toContainText('Café');
    await expect(picker).toBeFocused();
    await expect(page).toHaveURL(/companies\/create$/); // Enter picked; it did not submit

    // Opening again starts with an empty search; Escape leaves the choice alone.
    await page.keyboard.press('ArrowDown');
    await expect(search).toHaveValue('');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Escape');
    await expect(search).toBeHidden();
    await expect(picker).toContainText('Café');
});

// Enter came before the answer to what was typed, and picked the first of
// the list that was there: another amenity.
test('Enter in a picker of several waits for what was typed', async ({ page }) => {
    await page.goto('r/companies/create');
    await tab(page, 'Marketing').click();
    const search = page.getByRole('combobox', { name: 'Amenities' });
    await search.click();
    const options = page.getByRole('listbox', { name: 'Amenities' }).getByRole('option');
    await expect(options.first()).toBeVisible();
    const last = (await options.allInnerTexts()).at(-1)!;
    expect(last).not.toBe(await options.first().innerText());
    const picked = page.getByRole('button', { name: /^Remove / });
    await search.fill(last);
    await search.press('Enter');
    await search.press('Enter'); // a second one is no choice of its own
    await expect(picked).toHaveCount(1);
    await expect(picked).toHaveAccessibleName(`Remove ${last}`);
    await expect(search).toHaveValue('');
    await expect(options).not.toHaveCount(1);
    await expect(picked).toHaveCount(1);
});

test('an error in a list of items shows under that item', async ({ page }) => {
    await page.goto(`${await newCompany(page, unique('Items'))}/edit`);
    await tab(page, 'Contact and media').click();
    for (const n of [0, 1]) {
        await page.getByRole('button', { name: 'Add branch' }).click();
        await field(page, `branches.${n}.name`).fill(`Branch ${n}`);
        await field(page, `branches.${n}.city`).selectOption('Paris');
    }
    await field(page, 'branches.1.phone').fill('nonsense');
    await save(page);
    await expect(errorOf(page, 'branches.1.phone')).toHaveText('The format is not valid.');
    await expect(errorOf(page, 'branches.0.phone')).toHaveCount(0);
    await page.getByRole('button', { name: 'Remove item' }).nth(1).click();
    await save(page);
    await toast(page, 'Saved.');
});

test('the slug follows the name until it is edited', async ({ page }) => {
    await page.goto('r/companies/create');
    await field(page, 'name').fill('Çay Bahçesi & Co');
    await expect(field(page, 'slug')).toHaveValue('cay-bahcesi-co');
    await field(page, 'name').fill('Große Straße');
    await expect(field(page, 'slug')).toHaveValue('grosse-strasse');
    await field(page, 'slug').fill('tea-garden');
    await field(page, 'name').fill('Another name');
    await expect(field(page, 'slug')).toHaveValue('tea-garden');
});

test('asks before unsaved changes are lost', async ({ page }) => {
    const url = await newCompany(page, unique('Guarded'));
    await page.goto(`${url}/edit`);
    await field(page, 'name').fill('Changed');

    const amenities = page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: 'Amenities' });
    page.once('dialog', (d) => d.dismiss());
    await amenities.click();
    await expect(page).toHaveURL(`${url}/edit`);
    await expect(field(page, 'name')).toHaveValue('Changed');

    page.once('dialog', (d) => d.accept());
    await amenities.click();
    await expect(page).toHaveURL(/r\/amenities$/);

    // Nothing typed, nothing asked.
    await page.goto(`${url}/edit`);
    await expect(field(page, 'name')).toBeVisible();
    await page.getByRole('link', { name: 'Cancel' }).click();
    await expect(page).toHaveURL(url);
});

test('two people saving the same record: the second is told', async ({ page, browser, baseURL }) => {
    const url = await newCompany(page, unique('Shared'));
    await page.goto(`${url}/edit`);
    await expect(field(page, 'name')).toBeVisible();

    const context = await browser.newContext({ baseURL, locale: 'en-US' });
    const other = await context.newPage();
    await signIn(other, accounts.editor);
    const theirs = async (name: string) => {
        await other.goto(`${url}/edit`);
        await field(other, 'name').fill(name);
        await save(other);
        await expect(other.getByRole('heading', { name, level: 1 })).toBeVisible();
    };
    await theirs('Theirs first');

    await field(page, 'name').fill('Mine');
    await save(page);
    const dialog = page.getByRole('dialog').filter({ hasText: 'Someone else saved this record' });
    await expect(dialog).toContainText('Eddie Editor');
    await dialog.getByRole('button', { name: 'Load their version' }).click();
    await expect(field(page, 'name')).toHaveValue('Theirs first');

    await theirs('Theirs again');
    await field(page, 'name').fill('Mine after all');
    await save(page);
    const sent = page.waitForRequest((r) => r.method() === 'PATCH');
    await dialog.getByRole('button', { name: 'Save mine anyway' }).click();
    // Only the name is written over theirs; the rest is as they saved it.
    expect((await sent).postDataJSON()._changed).toEqual(['name']);
    await expect(page.getByRole('heading', { name: 'Mine after all', level: 1 })).toBeVisible();
    await context.close();
});

// late holds back the panel's answer about one thing until it is let go, as a
// slow line would; what was read before is on the screen meanwhile.
async function late(page: Page, address: RegExp): Promise<() => Promise<void>> {
    let go = () => {};
    const gate = new Promise<void>((resolve) => (go = resolve));
    await page.route(address, async (route) => {
        if (route.request().method() === 'GET') await gate;
        await route.continue();
    });
    return async () => {
        const came = page.waitForResponse((r) => address.test(r.url()) && r.request().method() === 'GET');
        go();
        await (await came).finished();
        await page.unroute(address);
        await page.waitForTimeout(300); // for the page to take it in
    };
}

test('what is typed stays when a newer answer comes in', async ({ page, browser, baseURL }) => {
    test.slow();
    // An answer older than ten seconds is asked for again; the clock is moved on for it.
    await page.clock.install();
    const url = await newCompany(page, unique('Held'));
    const context = await browser.newContext({ baseURL, locale: 'en-US' });
    const other = await context.newPage();
    await signIn(other, accounts.owner);
    const theirs = async (name: string, phone?: string) => {
        await other.goto(`${url}/edit`);
        await field(other, 'name').fill(name);
        if (phone) {
            await tab(other, 'Contact and media').click();
            await field(other, 'phone').fill(phone);
        }
        await save(other);
        await expect(other.getByRole('heading', { name, level: 1 })).toBeVisible();
        await page.clock.fastForward(11_000);
    };
    const dialog = page.getByRole('dialog').filter({ hasText: 'Someone else saved this record' });
    const api = new RegExp(`/api/r/companies/${url.split('/').pop()}$`);

    // The connection goes and comes back.
    await page.goto(`${url}/edit`);
    await field(page, 'name').fill('Typed');
    await theirs('Theirs first');
    await page.context().setOffline(true);
    await page.context().setOffline(false);
    await page.waitForTimeout(1500);
    await expect(field(page, 'name')).toHaveValue('Typed');
    await save(page);
    await dialog.getByRole('button', { name: 'Load their version' }).click();
    await expect(field(page, 'name')).toHaveValue('Theirs first');

    // The form is opened with what was read before, and the newer answer is
    // slower than the user.
    await page.getByRole('link', { name: 'Cancel' }).click();
    await theirs('Theirs again');
    let arrives = await late(page, api);
    await page.getByRole('link', { name: 'Edit', exact: true }).click();
    await field(page, 'name').fill('Typed again');
    await arrives();
    await expect(field(page, 'name')).toHaveValue('Typed again');
    await save(page);
    await dialog.getByRole('button', { name: 'Load their version' }).click();
    await expect(field(page, 'name')).toHaveValue('Theirs again');

    // With nothing typed, the form takes the newer answer.
    await page.getByRole('link', { name: 'Cancel' }).click();
    await theirs('Theirs once more');
    arrives = await late(page, api);
    await page.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(field(page, 'name')).toHaveValue('Theirs again');
    await arrives();
    await expect(field(page, 'name')).toHaveValue('Theirs once more');

    // One value on the record's page: what someone else saved is told too.
    await page.getByRole('link', { name: 'Cancel' }).click();
    await theirs('Theirs at last', '+44 20 555 0122');
    arrives = await late(page, api);
    const phone = shown(page, 'Phone');
    await phone.hover();
    await page.getByRole('button', { name: 'Edit Phone' }).click();
    await phone.getByRole('textbox').fill('+44 20 555 0111');
    await arrives();
    await expect(phone.getByRole('textbox')).toHaveValue('+44 20 555 0111');
    await save(page);
    await expect(phone).toContainText('Someone changed this record meanwhile');

    // The settings page is such a form too.
    await page.goto('settings');
    await expect(field(page, 'site_name')).toBeVisible();
    const menu = page.getByRole('navigation', { name: 'Menu' });
    await menu.getByRole('link', { name: 'Amenities' }).click();
    await other.goto('settings');
    await field(other, 'contact_email').fill(`${unique('help').replace(' ', '.')}@example.com`);
    await save(other);
    await toast(other, 'Saved');
    await page.clock.fastForward(11_000);
    arrives = await late(page, /\/api\/settings$/);
    await menu.getByRole('link', { name: 'Settings' }).click();
    await field(page, 'site_name').fill('Typed name');
    await arrives();
    await expect(field(page, 'site_name')).toHaveValue('Typed name');
    await context.close();
});

test('a file that is not what its name says is refused', async ({ page }) => {
    await page.goto('r/companies/create');
    await tab(page, 'Contact and media').click();
    const logo = page.locator('input[type=file]').first();
    await logo.setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: Buffer.from('<script>alert(1)</script>') });
    await expect(page.getByText(/Choose an image file|cannot be uploaded/)).toBeVisible();
    await logo.setInputFiles(picture('logo.png'));
    await expect(page.getByRole('button', { name: 'Change', exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Remove', exact: true }).click();
    await expect(page.getByText('Drop an image here, or choose one')).toBeVisible();
});

test('a change of one\'s own is not told as someone else\'s', async ({ page }) => {
    const name = unique('Own');
    await newCompany(page, name);
    const nobody = page.getByText(/Someone else saved this record|Someone changed this record/);
    const open = async () => {
        await page.getByPlaceholder('Search…').fill(name);
        await expect(rows(page)).toHaveCount(1);
    };

    // The form has been open; the phone number is then changed in the list.
    await page.goto('r/companies');
    await open();
    await rows(page).getByRole('link').first().click();
    await page.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(field(page, 'name')).toHaveValue(name);
    await page.getByRole('link', { name: 'Cancel' }).click();
    await page.getByRole('main').getByRole('link', { name: 'Companies' }).click();
    await open();
    await rows(page).getByRole('button', { name: 'Edit Phone' }).click();
    await rows(page).getByRole('textbox', { name: 'Phone' }).fill('+44 20 555 0133');
    let lists = 0;
    page.on('request', (r) => { if (/\/api\/r\/companies\?/.test(r.url())) lists++; });
    const numbers = page.waitForResponse(/\/api\/totals$/);
    await page.keyboard.press('Enter');
    await expect(rows(page).getByRole('button', { name: 'Edit Phone' })).toHaveText('+44 20 555 0133');
    // The list is not read again under the user: the row could move.
    await numbers;
    expect(lists).toBe(0);
    await rows(page).getByRole('link').first().click();
    await page.getByRole('link', { name: 'Edit', exact: true }).click();
    await field(page, 'name').fill(`${name} again`);
    await save(page);
    await expect(page.getByRole('heading', { name: `${name} again`, level: 1 })).toBeVisible();
    await expect(nobody).toHaveCount(0);

    // Two values open on the record's page: saving one keeps the other.
    const phone = shown(page, 'Phone');
    const city = shown(page, 'City');
    await phone.hover();
    await page.getByRole('button', { name: 'Edit Phone' }).click();
    await phone.getByRole('textbox').fill('+44 20 555 0144');
    await city.hover();
    await page.getByRole('button', { name: 'Edit City' }).click();
    await city.getByRole('combobox').selectOption('Prague');
    await city.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(city.getByRole('combobox')).toHaveCount(0);
    await phone.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(phone.getByRole('textbox')).toHaveCount(0);
    await expect(phone).toContainText('+44 20 555 0144');
    await expect(nobody).toHaveCount(0);
});

test('a record deleted in its form is in the activity at once', async ({ page }) => {
    const name = unique('Gone');
    await signIn(page, accounts.admin);
    await page.goto('r/amenities/create');
    await page.getByLabel('Amenity').fill(name);
    await save(page);
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    const menu = page.getByRole('navigation', { name: 'Menu' });
    const latest = page.locator('main ol li').first();
    await menu.getByRole('link', { name: 'Activity' }).click();
    await expect(latest).toContainText(/created/);
    await latest.getByRole('link', { name: new RegExp(name) }).click();

    // Nothing is asked about the record once it is gone.
    const asked: string[] = [];
    await page.getByRole('link', { name: 'Edit', exact: true }).click();
    await page.locator('main footer').getByRole('button', { name: 'Delete' }).click();
    page.on('response', (r) => { if (r.status() === 404) asked.push(r.url()); });
    await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await toast(page, 'Deleted');
    await menu.getByRole('link', { name: 'Activity' }).click();
    await expect(latest).toContainText(/deleted/);
    await expect(latest).toContainText(name);
    expect(asked).toEqual([]);
});

test('a form waits for its upload before it saves', async ({ page }) => {
    const name = unique('Waits');
    const url = await newCompany(page, name);
    await page.goto(`${url}/edit`);
    const button = page.getByRole('button', { name: 'Save', exact: true });
    const wait = page.locator('main footer').getByRole('button', { name: 'Uploading…' });

    // One file, several in a gallery: each holds the form until it is in.
    for (const [input, file] of [[0, 'logo.png'], [1, 'photo.png']] as const) {
        let go = () => {};
        const gate = new Promise<void>((resolve) => (go = resolve));
        await page.route(/\/api\/upload/, async (route) => {
            await gate;
            await route.continue();
        });
        await tab(page, 'Contact and media').click();
        await page.locator('input[type=file]').nth(input).setInputFiles(picture(file));
        await expect(wait).toBeDisabled();
        await expect(button).toHaveCount(0);
        // The keyboard's way to save waits too.
        await tab(page, 'General').click();
        await field(page, 'name').press('Enter');
        await expect(wait).toBeDisabled();
        await expect(page).toHaveURL(/\/edit$/);
        go();
        await expect(button).toBeEnabled();
        await page.unroute(/\/api\/upload/);
    }
    await save(page);
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    await page.goto(`${url}/edit`);
    await tab(page, 'Contact and media').click();
    await expect(page.getByRole('button', { name: 'Change', exact: true })).toBeVisible();
    await expect(page.locator('main form img')).toHaveCount(2);
});

// The pencil on a record's page saves one value, and a picture is one only
// when its upload is over: saved before, it was lost without a word.
test('the pencil waits for its upload before it saves', async ({ page }) => {
    const name = unique('Pencilled');
    await page.goto('r/categories/create');
    await field(page, 'name').fill(name);
    // Without a picture, which the field does not ask for.
    await save(page);
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();

    let go = () => {};
    const gate = new Promise<void>((resolve) => (go = resolve));
    await page.route(/\/api\/upload/, async (route) => {
        await gate;
        await route.continue();
    });
    const pictures = shown(page, 'Pictures');
    await pictures.hover();
    await page.getByRole('button', { name: 'Edit Pictures' }).click();
    await pictures.locator('input[type=file]').setInputFiles(picture('one.png'));
    await expect(pictures.getByRole('button', { name: 'Uploading…' }).last()).toBeDisabled();
    await expect(pictures.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
    go();
    await pictures.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(pictures.getByRole('button', { name: 'Edit Pictures' })).toBeVisible();
    await expect(pictures.locator('img')).toHaveCount(1);
    await page.reload();
    await expect(pictures.locator('img')).toHaveCount(1);
});

// Two files picked one after the other end in any order: the last one picked
// is the field's, and one whose field was emptied meanwhile stays out.
test('of two uploads the last one picked counts', async ({ page }) => {
    await page.goto('r/companies/create');
    await tab(page, 'Contact and media').click();
    const gates: (() => void)[] = [];
    await page.route(/\/api\/upload/, async (route) => {
        const n = gates.length;
        await new Promise<void>((resolve) => gates.push(resolve));
        // Given up by the page, an upload can no longer be answered.
        await route.fulfill({ json: { path: `admin/companies/file-${n}.png`, url: `/file-${n}.png` } }).catch(() => {});
    });
    await page.route(/\/file-\d\.png$/, (route) => route.fulfill({ contentType: 'image/png', body: picture('x.png').buffer }));
    const logo = page.locator('input[type=file]').first();
    const held = page.getByText(/^file-\d\.png$/);
    await logo.setInputFiles(picture('wrong.png'));
    await expect.poll(() => gates.length).toBe(1);
    await logo.setInputFiles(picture('right.png', 48));
    await expect.poll(() => gates.length).toBe(2);
    gates[1]();
    await expect(held).toHaveText('file-1.png');
    gates[0]();
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
    await expect(held).toHaveText('file-1.png');

    await logo.setInputFiles(picture('late.png', 64));
    await expect.poll(() => gates.length).toBe(3);
    await page.getByRole('button', { name: 'Remove', exact: true }).click();
    gates[2]();
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
    await expect(held).toHaveCount(0);
});

// Files dropped during an upload wait for it: they were left out.
test('files dropped during an upload follow it', async ({ page }) => {
    await page.goto('r/categories/create');
    const pictures = field(page, 'pictures');
    const go = await held(page, /\/api\/upload/);
    const drop = async (...names: string[]) => {
        const data = await page.evaluateHandle((files) => {
            const t = new DataTransfer();
            for (const f of files) t.items.add(new File([Uint8Array.from(atob(f.body), (c) => c.charCodeAt(0))], f.name, { type: 'image/png' }));
            return t;
        }, names.map((name) => ({ name, body: picture(name).buffer.toString('base64') })));
        await pictures.locator('button.border-dashed').dispatchEvent('drop', { dataTransfer: data });
    };
    await drop('one.png');
    await expect(pictures.locator('button.border-dashed')).toHaveText('Uploading…');
    await drop('two.png', 'three.png');
    await drop('four.png');
    go();
    await expect(pictures.getByRole('listitem')).toHaveCount(4);
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();

    await page.goto('r/companies/create');
    await tab(page, 'Contact and media').click();
    const photos = field(page, 'photos');
    const release = await held(page, /\/api\/upload/);
    const input = photos.locator('input[type=file]');
    await input.setInputFiles(picture('one.png'));
    await input.setInputFiles([picture('two.png'), picture('three.png')]);
    release();
    await expect(page.getByText('3 of 8 images')).toBeVisible();
});

// An upload given up with the pencil held up the save of the next one.
test('a pencil opened again starts anew', async ({ page }) => {
    await page.goto('r/categories/create');
    await field(page, 'name').fill(unique('Again'));
    await save(page);
    const pictures = shown(page, 'Pictures');
    const edit = page.getByRole('button', { name: 'Edit Pictures' });
    const saves = pictures.getByRole('button', { name: 'Save', exact: true });
    let uploads = 0;
    let go = () => {};
    const gate = new Promise<void>((resolve) => (go = resolve));
    await page.route(/\/api\/upload/, async (route) => {
        if (uploads++ === 0) await gate;
        await route.continue().catch(() => {});
    });
    await pictures.hover();
    await edit.click();
    await pictures.locator('input[type=file]').setInputFiles(picture('wrong.png'));
    await expect(saves).toHaveCount(0);
    await pictures.getByRole('button', { name: 'Cancel' }).click();
    await edit.click();
    await pictures.locator('input[type=file]').setInputFiles(picture('right.png'));
    await expect(saves).toBeEnabled();
    go();
    await expect(pictures.getByRole('listitem')).toHaveCount(1);
    await pictures.getByRole('button', { name: 'Cancel' }).click();

    // A save that fails once the pencil is closed is told at the next opening.
    const fail = await held(page, /\/api\/r\/categories\/\d+$/, 'PATCH', (route) => route.fulfill({ status: 422, json: { message: 'Invalid.', errors: { color: [{ rule: 'message', value: 'Not that one.' }] } } }));
    const color = shown(page, 'Color');
    await color.hover();
    await page.getByRole('button', { name: 'Edit Color' }).click();
    await color.getByRole('textbox').fill('#123456');
    await color.getByRole('button', { name: 'Save', exact: true }).click();
    await color.getByRole('button', { name: 'Cancel' }).click();
    const answered = page.waitForResponse((r) => r.request().method() === 'PATCH');
    fail();
    await answered;
    await page.getByRole('button', { name: 'Edit Color' }).click();
    await expect(color.getByText('Not that one.')).toBeVisible();
});

test('a picture no browser draws is listed as a file', async ({ page }) => {
    await page.route(/\/api\/r\/categories\/1$/, async (route) => {
        const res = await route.fetch();
        const body = await res.json();
        const file = (name: string, mime: string) => ({ id: name, path: `x/${name}`, name, mime, size: 2048, url: `/x/${name}` });
        body.data.pictures = [file('phone.heic', 'image/heic'), file('drawn.png', 'image/png')];
        await route.fulfill({ response: res, json: body });
    });
    await page.route(/\/x\/drawn\.png$/, (route) => route.fulfill({ contentType: 'image/png', body: picture('x.png').buffer }));
    await page.goto('r/categories/1/edit');
    const items = field(page, 'pictures').getByRole('listitem');
    await expect(items).toHaveCount(2);
    await expect(items.nth(0).locator('img')).toHaveCount(0);
    await expect(items.nth(0)).toContainText('phone.heic');
    // It is an image all the same: it keeps its words for who cannot see it.
    await expect(items.nth(0).getByRole('textbox')).toBeVisible();
    await expect(items.nth(1).locator('img')).toHaveCount(1);
});

test('pictures of the media library keep their order and what they show', async ({ page }) => {
    const name = unique('Pictured');
    await page.goto('r/categories/create');
    await field(page, 'name').fill(name);
    const files = field(page, 'pictures');
    const chosen = page.locator('main form input[type=file]');
    const alt = (file: string) => files.getByLabel(`Description of ${file}`);
    const order = () => files.getByRole('textbox').evaluateAll((all) => all.map((one) => (one as HTMLInputElement).value));

    await chosen.setInputFiles({ name: 'fake.png', mimeType: 'image/png', buffer: Buffer.from('<script>alert(1)</script>') });
    await expect(files.getByRole('alert')).toBeVisible();
    await chosen.setInputFiles([picture('one.png'), picture('two.png', 48), picture('three.png', 64)]);
    await expect(files.getByText('3 of 4')).toBeVisible();
    await expect(files.getByRole('alert')).toHaveCount(0);
    // Two more than there is room for: the first of them is taken.
    await chosen.setInputFiles([picture('four.png'), picture('five.png')]);
    await expect(files.getByText('4 of 4')).toBeVisible();
    await expect(files.getByRole('alert')).toHaveText('At most 4');
    await expect(files.getByRole('button', { name: 'Drop pictures here, or click to choose' })).toHaveCount(0);

    for (const file of ['one', 'two', 'three', 'four']) await alt(`${file}.png`).fill(`Picture ${file}`);
    await files.getByRole('button', { name: 'Remove two.png' }).click();
    await files.getByRole('listitem').filter({ has: page.getByLabel('Description of three.png') }).getByRole('button', { name: 'Move left' }).click();
    expect(await order()).toEqual(['Picture three', 'Picture one', 'Picture four']);
    await save(page);

    // The record's page shows them in that order, each with its words.
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    const pictures = shown(page, 'Pictures').getByRole('img');
    await expect(pictures).toHaveCount(3);
    expect(await pictures.evaluateAll((all) => all.map((one) => one.getAttribute('alt')))).toEqual(['Picture three', 'Picture one', 'Picture four']);

    await page.goto(`${page.url()}/edit`);
    await expect(files.getByText('3 of 4')).toBeVisible();
    expect(await order()).toEqual(['Picture three', 'Picture one', 'Picture four']);
    await files.getByRole('listitem').first().getByRole('button', { name: 'Move right' }).click();
    await save(page);
    await toast(page, 'Saved.');
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
    expect(await pictures.evaluateAll((all) => all.map((one) => one.getAttribute('alt')))).toEqual(['Picture one', 'Picture three', 'Picture four']);
});

test('a refusal without a field of its own, and a failed server, show above the form', async ({ page, problems }) => {
    await page.goto('r/categories/create');
    const name = unique('Refused');
    await field(page, 'name').fill(name);
    const writes = '**/api/r/categories';
    const alert = page.locator('form').getByRole('alert');
    for (const [status, message, said] of [
        [422, 'A record with these values already exists.', 'A record with these values already exists.'],
        [500, 'Server Error', 'Something went wrong on the server. Try again in a moment.'],
        [403, 'This action is unauthorized.', 'You may not do this.'],
    ] as const) {
        await page.route(writes, (route) => (route.request().method() === 'POST' ? route.fulfill({ status, json: { message } }) : route.continue()));
        await save(page);
        await expect(alert).toHaveText(said);
        await page.unroute(writes);
    }
    await expect(field(page, 'name')).toHaveValue(name);
    // The browser logs the failures this test made.
    problems.splice(0, problems.length, ...problems.filter((p) => !/status of (422|500|403)/.test(p)));
});

test('an upload counts only when the panel itself answered', async ({ page }) => {
    await page.goto('r/companies/create');
    await tab(page, 'Contact and media').click();
    const logo = page.locator('input[type=file]').first();
    // A proxy's own page, with a 200.
    await page.route('**/api/upload?*', (route) => route.fulfill({ status: 200, contentType: 'text/html', body: '<h1>Please wait</h1>' }));
    await logo.setInputFiles(picture('logo.png'));
    await expect(page.getByText('The server sent an answer the panel cannot read.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Change', exact: true })).toHaveCount(0);
    await page.unroute('**/api/upload?*');

    // With something typed, a session that has ended keeps the page and says so.
    await tab(page, 'General').click();
    await field(page, 'name').fill('Typed first');
    await tab(page, 'Contact and media').click();
    await page.waitForLoadState('networkidle');
    await page.context().clearCookies();
    await logo.setInputFiles(picture('logo.png'));
    await expect(page.getByText('Your session has expired.')).toBeVisible();
    await tab(page, 'General').click();
    await expect(field(page, 'name')).toHaveValue('Typed first');
});

test('a step does not let an empty required field by', async ({ page }) => {
    await page.goto('r/users/create');
    await page.getByRole('button', { name: 'Next' }).click();
    await expect(page.getByText('This field is required.')).toHaveCount(3);
    const name = unique('Step');
    await field(page, 'name').fill(name);
    await field(page, 'email').fill(`${name.replace(' ', '.')}@example.com`);
    await field(page, 'password').fill('long enough');
    await page.getByRole('button', { name: 'Next' }).click();
    await page.getByText('Viewer', { exact: true }).click();
    await page.getByRole('button', { name: 'Back', exact: true }).click();
    await expect(field(page, 'name')).toHaveValue(name);
    await page.getByRole('button', { name: 'Next' }).click();
    await save(page);
    await expect(page.getByRole('heading', { name, level: 1 })).toBeVisible();
});

test('adds a related record over its parent', async ({ page }) => {
    const name = unique('Related');
    await page.goto('r/categories');
    await rows(page).filter({ hasText: 'Café' }).getByRole('link').first().click();
    await page.getByRole('link', { name: 'New company' }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByRole('button', { name: 'Category' })).toContainText('Café');
    await dialog.locator('#field-name').fill(name);
    // Closing with something typed asks first.
    page.once('dialog', (d) => d.dismiss());
    await dialog.getByRole('button', { name: 'Close' }).click();
    await expect(dialog.locator('#field-name')).toHaveValue(name);
    await dialog.getByRole('tab', { name: 'Contact and media' }).click();
    await dialog.locator('#field-phone').fill('+44 20 555 0150');
    await dialog.getByRole('button', { name: 'Save', exact: true }).click();
    await toast(page, 'Created.');
    await expect(dialog).toHaveCount(0);
    await expect(page).toHaveURL(/r\/categories\/\d+/);
    await expect(page.locator('main table').first()).toContainText(name);
});

test('edits one value on the record page', async ({ page }) => {
    await page.goto(await newCompany(page, unique('Pencil')));
    const phone = shown(page, 'Phone');
    await phone.hover();
    await page.getByRole('button', { name: 'Edit Phone' }).click();
    await phone.getByRole('textbox').fill('no');
    await save(page);
    await expect(phone).toContainText('The format is not valid.');
    await phone.getByRole('textbox').fill('+44 20 555 0177');
    await save(page);
    await expect(phone.getByRole('textbox')).toHaveCount(0);
    await page.reload();
    await expect(phone).toContainText('+44 20 555 0177');
});

test('rich text takes pasted words, not their markup', async ({ page }) => {
    const url = await newCompany(page, unique('Paste'));
    await page.goto(`${url}/edit`);
    await tab(page, 'Marketing').click();
    const area = page.getByRole('textbox', { name: 'Special offer' });
    const tools = page.getByRole('toolbar', { name: 'Formatting' });
    await area.click();
    await area.evaluate((el) => {
        const data = new DataTransfer();
        data.setData('text/html', '<img src=x onerror="window.pwned=1"><b style="color:red">Pasted</b>');
        data.setData('text/plain', 'Pasted');
        el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
    });
    await expect(area).toHaveText('Pasted');
    expect(await area.innerHTML()).not.toContain('<img');
    await page.keyboard.press('Control+a');
    await tools.getByRole('button', { name: 'Italic' }).click();
    // A link may only go to the web or an address.
    page.once('dialog', (d) => d.accept('javascript:alert(1)'));
    await tools.getByRole('button', { name: 'Link' }).click();
    expect(await area.innerHTML()).not.toContain('javascript:');
    await save(page);
    await toast(page, 'Saved.');
    await expect(shown(page, 'Special offer').locator('i, em')).toHaveText('Pasted');
});

test('staying on an unsaved form keeps its address', async ({ page }) => {
    await page.goto('r/companies');
    await page.getByRole('link', { name: 'New company' }).click();
    await page.locator('#field-name').fill('Not saved yet');
    page.once('dialog', (d) => d.dismiss());
    await page.evaluate(() => history.back());
    await expect(page).toHaveURL(/companies\/create$/);
    await expect(page.locator('#field-name')).toHaveValue('Not saved yet');
    page.once('dialog', (d) => d.accept());
    await page.evaluate(() => history.back());
    await expect(page).toHaveURL(/r\/companies$/);
    await expect(rows(page).first()).toBeVisible();
});

// The settings, an action and a page draw a Repeater as a record's form
// does, and leave a Hidden field out of sight while its value goes along.
test('the settings hold a list of small forms', async ({ page }) => {
    await page.goto('settings');
    await page.getByRole('button', { name: 'Add link' }).click();
    await field(page, 'footer_links.0.text').fill('Terms');
    await save(page);
    await expect(errorOf(page, 'footer_links.0.url')).toHaveText('This field is required.');
    await field(page, 'footer_links.0.url').fill('https://example.com/terms');
    await save(page);
    await toast(page, 'Saved.');
    await page.reload();
    await expect(field(page, 'footer_links.0.text')).toHaveValue('Terms');
    await expect(field(page, 'footer_links.0.url')).toHaveValue('https://example.com/terms');
    await page.getByRole('button', { name: 'Remove item' }).click();
    await save(page);
    await toast(page, 'Saved.');
    await page.reload();
    await expect(page.getByRole('button', { name: 'Add link' })).toBeVisible();
    await expect(field(page, 'footer_links.0.text')).toHaveCount(0);
});

// A row added or taken out while a save is on its way: it left the screen but
// not the form, where it stopped every save after it.
test('a link added while the settings are saved stays', async ({ page }) => {
    await page.goto('settings');
    const saves = page.getByRole('button', { name: 'Save', exact: true });
    const add = page.getByRole('button', { name: 'Add link' });
    const text = (n: number) => field(page, `footer_links.${n}.text`);
    const link = async (n: number, name: string) => {
        await add.click();
        await text(n).fill(name);
        await field(page, `footer_links.${n}.url`).fill('https://example.com/');
    };
    // during does something while a save waits for its answer.
    const during = async (change: () => Promise<void>) => {
        const go = await held(page, /\/api\/settings$/, 'PATCH');
        await saves.click();
        await expect(saves).toBeDisabled();
        await change();
        go();
        await toast(page, 'Saved.');
        await expect(saves).toBeEnabled();
    };
    await link(0, 'Terms');
    await during(async () => { await add.click(); });
    await expect(text(1)).toBeVisible();
    await text(1).fill('Privacy');
    await field(page, 'footer_links.1.url').fill('https://example.com/');
    await during(async () => { await page.getByRole('button', { name: 'Remove item' }).first().click(); });
    await expect(text(0)).toHaveValue('Privacy');
    await expect(text(1)).toHaveCount(0);
    await saves.click();
    await expect(saves).toBeEnabled();
    await page.goto('r/companies');
    await expect(rows(page).first()).toBeVisible();
    await page.goto('settings');
    await expect(text(0)).toHaveValue('Privacy');
    await expect(text(1)).toHaveCount(0);
    await page.getByRole('button', { name: 'Remove item' }).click();
    await saves.click();
    await expect(saves).toBeEnabled();
    await page.reload();
    await expect(add).toBeVisible();
    await expect(text(0)).toHaveCount(0);
});

const orderFields = [
    { name: 'lines', type: 'repeater', label: 'Lines', add_label: 'Add line', rules: { required: true }, fields: [
        { name: 'code', type: 'text', label: 'Code', rules: { required: true } },
        { name: 'source', type: 'hidden', label: 'Source', rules: {} },
    ] },
    { name: 'channel', type: 'hidden', label: 'Channel', rules: {}, default: 'desk' },
];

test("an action's form holds a list and a hidden value", async ({ page }) => {
    await page.route('**/api/schema', async (route) => {
        const schema = await (await route.fetch()).json();
        schema.resources.find((r: { slug: string }) => r.slug === 'companies').actions.find((a: { name: string }) => a.name === 'publish_drafts').form = orderFields;
        await route.fulfill({ json: schema });
    });
    // Without the schema the page carries, the panel asks for it.
    await page.route((url) => url.pathname.endsWith('/admin/r/companies'), async (route) => {
        const html = await (await route.fetch()).text();
        await route.fulfill({ body: html.replace(/ data-boot="[^"]*"/, ''), contentType: 'text/html' });
    });
    let sent: unknown;
    let refuse = true;
    await page.route('**/actions/publish_drafts', (route) => {
        sent = route.request().postDataJSON().values;
        if (refuse) return route.fulfill({ status: 422, json: { message: 'The given data was invalid.', errors: { 'lines.1.code': [{ rule: 'message', value: 'Sold out.' }] } } });
        return route.fulfill({ json: { message: 'Ordered.', count: 0 } });
    });
    await page.goto('r/companies');
    await page.getByRole('button', { name: 'Publish drafts' }).click();
    const dialog = page.getByRole('dialog');
    const add = dialog.getByRole('button', { name: 'Add line' });
    await add.click();
    await field(page, 'lines.0.code').fill('A1');
    await add.click();
    await field(page, 'lines.1.code').fill('B2');
    await expect(dialog.getByText('Channel')).toHaveCount(0);
    await expect(dialog.getByText('Source')).toHaveCount(0);
    await dialog.getByRole('button', { name: 'Publish drafts' }).click();
    // What is refused in an item is said under it, and has the focus.
    await expect(errorOf(page, 'lines.1.code')).toHaveText('Sold out.');
    await expect(field(page, 'lines.1.code')).toBeFocused();
    refuse = false;
    await dialog.getByRole('button', { name: 'Publish drafts' }).click();
    await toast(page, 'Ordered.');
    expect(sent).toEqual({ lines: [{ code: 'A1' }, { code: 'B2' }], channel: 'desk' });
});

test("a page's form holds a list and a hidden value", async ({ page }) => {
    await page.route('**/api/pages/reports', async (route) => {
        const body = await (await route.fetch()).json();
        const form = body.blocks.find((b: { name?: string }) => b.name === 'rename_city');
        Object.assign(form, { form: orderFields, values: { channel: 'desk' } });
        await route.fulfill({ json: body });
    });
    let sent: unknown;
    await page.route('**/api/pages/reports/forms/rename_city', (route) => {
        sent = route.request().postDataJSON();
        return route.fulfill({ json: { message: 'Ordered.' } });
    });
    await page.goto('p/reports');
    const run = page.getByRole('button', { name: 'Rename' });
    await run.click();
    // The list as a whole is missing: it is told there, and has the focus.
    await expect(errorOf(page, 'lines')).toHaveText('This field is required.');
    await expect(field(page, 'lines')).toBeFocused();
    await page.getByRole('button', { name: 'Add line' }).click();
    await field(page, 'lines.0.code').fill('A1');
    await expect(page.getByText('Channel', { exact: true })).toHaveCount(0);
    await run.click();
    await page.getByRole('dialog').getByRole('button', { name: 'Rename' }).click();
    await toast(page, 'Ordered.');
    expect(sent).toEqual({ lines: [{ code: 'A1' }], channel: 'desk' });
});

// What a save refuses of a Repeater as a whole, such as too few items, is
// told on it and does not stand in the way of the next save.
test('a list refused as a whole is saved once it is right', async ({ page }) => {
    await newCompany(page, unique('Refused list'));
    await page.getByRole('link', { name: 'Edit', exact: true }).click();
    let refused = false;
    await page.route('**/api/r/companies/*', (route) => {
        if (route.request().method() !== 'PATCH' || refused) return route.fallback();
        refused = true;
        return route.fulfill({ status: 422, json: { message: 'The given data was invalid.', errors: { branches: [{ rule: 'min_items', value: 1 }] } } });
    });
    await field(page, 'name').fill(unique('Refused list'));
    await save(page);
    await expect(errorOf(page, 'branches')).toBeVisible();
    await expect(field(page, 'branches')).toBeFocused();
    await page.getByRole('button', { name: 'Add branch' }).click();
    await field(page, 'branches.0.name').fill('Harbour');
    await field(page, 'branches.0.city').selectOption('Lisbon');
    await save(page);
    await toast(page, 'Saved.');
});

test('a value that does not show for the record has no pencil', async ({ page }) => {
    const url = await newCompany(page, unique('Waiting'));
    let waiting: string[] | undefined = ['phone'];
    await page.route('**/api/view/companies/*', async (route) => {
        const answer = await route.fetch();
        await route.fulfill({ response: answer, json: { ...(await answer.json()), waiting } });
    });
    await page.goto(url);
    await expect(page.getByRole('button', { name: 'Edit City' })).toHaveCount(1);
    await expect(page.getByRole('button', { name: 'Edit Phone' })).toHaveCount(0);
    waiting = undefined;
    await page.reload();
    await expect(page.getByRole('button', { name: 'Edit Phone' })).toHaveCount(1);
});

// The server refuses a changed list that holds an option it no longer offers,
// and the form had no box to take it out with.
test('an option that is no longer offered can be unticked', async ({ page }) => {
    const url = await newCompany(page, unique('Retired'));
    const id = url.split('/').at(-1);
    await page.route(`**/api/r/companies/${id}`, async (route) => {
        if (route.request().method() !== 'GET') return route.fallback();
        const answer = await route.fetch();
        const body = await answer.json();
        await route.fulfill({ response: answer, json: { ...body, data: { ...body.data, payments: '["cash","cheque"]' } } });
    });
    await page.goto(`${url}/edit`);
    await tab(page, 'Service').click();
    const group = page.locator('#field-payments');
    await expect(group.getByLabel('cheque')).toBeChecked();
    await group.getByLabel('Card').check();
    await save(page);
    await expect(errorOf(page, 'payments')).toHaveText('Choose one of the options.');
    await group.getByLabel('cheque').click();
    await expect(group.getByLabel('cheque')).toHaveCount(0);
    await save(page);
    await toast(page, 'Saved.');
    await page.goto(url);
    await expect(shown(page, 'Payment methods')).toContainText('Card');
    await expect(shown(page, 'Payment methods')).toContainText('Cash');
});

// The form can be typed in while the answer to a save is on its way. What was
// typed then was not in the record, and the form closed over it with "Saved."
const notAll = 'Saved, but without what you typed after that.';

test('what is typed while a record is saved is still to be saved', async ({ page }) => {
    const name = unique('Late');
    const url = await newCompany(page, name);
    await page.goto(`${url}/edit`);
    await expect(field(page, 'name')).toHaveValue(name);
    const go = await held(page, /\/api\/r\/companies\/\d+$/, 'PATCH');
    await field(page, 'name').fill(`${name} first`);
    await tab(page, 'Contact and media').click();
    await save(page);
    await field(page, 'phone').fill('+44 20 555 0123');
    go();
    await toast(page, notAll);
    await expect(page).toHaveURL(`${url}/edit`);
    await expect(field(page, 'phone')).toHaveValue('+44 20 555 0123');

    // It counts as not saved, and the next save writes it, over no one.
    page.once('dialog', (d) => d.dismiss());
    await page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: 'Amenities' }).click();
    await expect(page).toHaveURL(`${url}/edit`);
    await save(page);
    await expect(page).toHaveURL(url);
    await toast(page, /^Saved\.$/);
    await expect(page.getByRole('heading', { name: `${name} first`, level: 1 })).toBeVisible();
    await expect(shown(page, 'Phone')).toContainText('+44 20 555 0123');
});

test('what is typed while a new record is saved goes into that record', async ({ page }) => {
    const name = unique('Once');
    await page.goto('r/amenities/create');
    await field(page, 'name').fill(name);
    const go = await held(page, /\/api\/r\/amenities$/);
    await save(page);
    await field(page, 'name').fill(`${name} more`);
    go();
    await toast(page, notAll);
    await expect(field(page, 'name')).toHaveValue(`${name} more`);
    await save(page);
    await expect(page.getByRole('heading', { name: `${name} more`, level: 1 })).toBeVisible();
    await page.goto(`r/amenities?search=${encodeURIComponent(name)}`);
    await expect(rows(page)).toHaveCount(1);
});

// The value was kept, under the name and the picture of the one saved before it.
test('what is picked while a record is saved shows its own name and picture', async ({ page }) => {
    const url = await newCompany(page, unique('Picked'));
    const logo = page.locator('input[type=file]').first();
    const width = () => page.locator('form img').first().evaluate((img: HTMLImageElement) => img.naturalWidth);
    await page.goto(`${url}/edit`);
    await pick(page, 'Category', 'Pharmacy');
    await tab(page, 'Contact and media').click();
    await logo.setInputFiles(picture('one.png', 31));
    await expect.poll(width).toBe(31);
    const go = await held(page, /\/api\/r\/companies\/\d+$/, 'PATCH');
    await save(page);
    await logo.setInputFiles(picture('two.png', 47));
    await expect.poll(width).toBe(47);
    await tab(page, 'General').click();
    await pick(page, 'Category', 'Restaurant');
    go();
    await toast(page, notAll);
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
    await expect(page.getByRole('button', { name: 'Category' })).toContainText('Restaurant');
    await tab(page, 'Contact and media').click();
    await expect.poll(width).toBe(47);
    await save(page);
    await expect(page).toHaveURL(url);
    await expect(shown(page, 'Category')).toHaveText('Restaurant');
});

// A record made by a save after which its form stayed open: the form begins
// again without being opened again, and kept the name last picked.
test("their version of a record just made is shown with its own names", async ({ page, context }) => {
    const name = unique('Theirs');
    await page.goto('r/companies/create');
    await field(page, 'name').fill(name);
    await pick(page, 'Category', 'Pharmacy');
    await tab(page, 'Contact and media').click();
    await field(page, 'phone').fill('+44 20 555 0199');
    const go = await held(page, /\/api\/r\/companies$/);
    const made = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith('/api/r/companies'));
    await save(page);
    await field(page, 'phone').fill('+44 20 555 0100');
    go();
    await toast(page, notAll);
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
    const { id } = await (await made).json();

    const other = await context.newPage();
    await other.goto(`r/companies/${id}/edit`);
    await field(other, 'name').fill(`${name} theirs`);
    await save(other);
    await expect(other.getByRole('heading', { name: `${name} theirs`, level: 1 })).toBeVisible();

    await tab(page, 'General').click();
    await pick(page, 'Category', 'Restaurant');
    await save(page);
    await page.getByRole('button', { name: 'Load their version' }).click();
    await expect(field(page, 'name')).toHaveValue(`${name} theirs`);
    await expect(page.getByRole('button', { name: 'Category' })).toContainText('Pharmacy');
});

test('what is typed while the pencil saves is still to be saved', async ({ page }) => {
    await page.goto(await newCompany(page, unique('Quick')));
    const phone = shown(page, 'Phone');
    await phone.hover();
    await page.getByRole('button', { name: 'Edit Phone' }).click();
    const go = await held(page, /\/api\/r\/companies\/\d+$/, 'PATCH');
    await phone.getByRole('textbox').fill('+44 20 555 0101');
    await save(page);
    await phone.getByRole('textbox').fill('+44 20 555 0102');
    go();
    await expect(phone).toContainText(notAll);
    await expect(phone.getByRole('textbox')).toHaveValue('+44 20 555 0102');
    await save(page);
    await expect(phone.getByRole('textbox')).toHaveCount(0);
    await page.reload();
    await expect(phone).toContainText('+44 20 555 0102');
});

// It opened empty, and saved that over the value without asking whether
// someone else had changed it.
test('the pencil does not save a record it could not read', async ({ page }) => {
    await page.goto(await newCompany(page, unique('Unread')));
    const phone = shown(page, 'Phone');
    const reads = /\/api\/r\/companies\/\d+$/;
    await page.route(reads, (route) => route.fulfill({ status: 403, json: { message: 'Not now.' } }));
    await phone.hover();
    await page.getByRole('button', { name: 'Edit Phone' }).click();
    await expect(phone.getByRole('alert')).toHaveText('Not now.');
    await expect(phone.getByRole('textbox')).toHaveCount(0);
    await expect(phone.getByRole('button', { name: 'Save', exact: true })).toHaveCount(0);
    await page.unroute(reads);
    await phone.getByRole('button', { name: 'Try again' }).click();
    await expect(phone.getByRole('textbox')).toHaveValue('+44 20 555 0199');
    await expect(phone.getByRole('button', { name: 'Save', exact: true })).toBeEnabled();
});

// The close button and Escape pressed the form's Cancel, and this has none.
test('a related form that could not be loaded closes', async ({ page }) => {
    await page.goto('r/categories');
    await rows(page).filter({ hasText: 'Café' }).getByRole('link').first().click();
    await page.route(/\/api\/r\/companies\/\d+$/, (route) => route.fulfill({ status: 403, json: { message: 'Not now.' } }));
    const dialog = page.getByRole('dialog');
    for (const close of [() => dialog.getByRole('button', { name: 'Close' }).click(), () => page.keyboard.press('Escape')]) {
        await rows(page).first().getByRole('button', { name: /^Row actions/ }).click();
        await page.getByRole('menuitem', { name: 'Edit' }).click();
        await expect(dialog).toContainText('You are not allowed');
        await close();
        await expect(dialog).toHaveCount(0);
    }
});
