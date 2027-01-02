import { type Route } from '@playwright/test';

import { accounts, expect, rows, signIn, test, toast, type Locator, type Page } from './panel';

// Several pieces of the panel's code hold a form, and what was put right in one of
// them used to be wrong in the next. Here each is given the same fields, and
// every behaviour is asked of every form. A new form is added to places.

const plain = (name: string, label: string, more = {}) => ({ name, type: 'text', label, rules: {}, ...more });
const fields = [
    plain('alpha', 'Alpha'),
    plain('title', 'Title', { translatable: true }),
    // Enough of them that the top of the form is out of sight at its button.
    ...Array.from({ length: 12 }, (_, i) => ({ name: `filler${i}`, type: 'textarea', label: `Filler ${i}`, rules: {} })),
    plain('omega', 'Omega'),
    plain('waiting', 'Waiting', { when: { field: 'omega', values: ['open'] } }),
    { name: 'owner_id', type: 'belongs_to', label: 'Owner', resource: 'categories', rules: {} },
];

// json answers every GET to url with what change makes of the real answer.
async function json(page: Page, url: string, change: (real: any) => unknown) {
    await page.route(url, async (route) => {
        if (route.request().method() !== 'GET') return route.fallback();
        return route.fulfill({ json: change(await (await route.fetch()).json()) });
    });
}

// inSchema changes the companies' part of the schema. The page carries one of
// its own, without which the panel asks for it.
async function inSchema(page: Page, change: (companies: any) => void) {
    await json(page, '**/api/schema', (schema) => {
        schema.locales = ['en', 'tr'];
        change(schema.resources.find((r: { slug: string }) => r.slug === 'companies'));
        return schema;
    });
    await page.route(
        (url) => /\/admin\/(r|p|settings|profile)/.test(url.pathname),
        async (route) => {
            if (route.request().resourceType() !== 'document') return route.fallback();
            const html = await (await route.fetch()).text();
            await route.fulfill({ body: html.replace(/ data-boot="[^"]*"/, ''), contentType: 'text/html' });
        },
    );
}

interface Place {
    // open shows the form.
    open: (page: Page) => Promise<void>;
    // writes is where it is sent.
    method: string;
    url: RegExp;
    button: string;
    done: object;
    form: (page: Page) => Locator;
    // sent is what of the request are the values.
    sent?: (body: any) => any;
    // closes is a form in a dialog, which Escape closes.
    closes?: boolean;
}

const main = (page: Page) => page.locator('main form');
const onPage = (path: string, button: string) => async (page: Page) => {
    await page.goto(path);
    await expect(main(page).getByRole('button', { name: button, exact: true })).toBeVisible();
};

const places: Record<string, Place> = {
    'a new record': {
        open: async (page) => {
            await inSchema(page, (companies) => (companies.form = fields));
            await onPage('r/companies/create', 'Save')(page);
        },
        method: 'POST', url: /\/api\/r\/companies$/, button: 'Save', done: { id: 1 }, form: main,
    },
    'a record that is there': {
        open: async (page) => {
            await inSchema(page, (companies) => (companies.form = fields));
            await page.goto('r/companies');
            const record = new URL((await rows(page).first().getByRole('link').first().getAttribute('href'))!, page.url());
            await onPage(`${record.pathname}/edit`, 'Save')(page);
        },
        method: 'PATCH', url: /\/api\/r\/companies\/\d+$/, button: 'Save', done: { id: 1 }, form: main,
    },
    "a related record in its parent's dialog": {
        open: async (page) => {
            await inSchema(page, (companies) => (companies.form = fields));
            await page.goto('r/categories');
            await rows(page).filter({ hasText: 'Café' }).getByRole('link').first().click();
            await page.getByRole('link', { name: 'New company' }).click();
            await expect(page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true })).toBeVisible();
        },
        method: 'POST', url: /\/api\/r\/companies\?/, button: 'Save', done: { id: 1 },
        form: (page) => page.getByRole('dialog').filter({ has: page.locator('form') }), closes: true,
    },
    'an action': {
        open: async (page) => {
            await inSchema(page, (companies) => (companies.actions.find((a: { name: string }) => a.name === 'publish_drafts').form = fields));
            await page.goto('r/companies');
            await page.getByRole('button', { name: 'Publish drafts' }).click();
            await expect(page.getByRole('dialog')).toBeVisible();
        },
        method: 'POST', url: /\/actions\/publish_drafts$/, button: 'Publish drafts', done: { message: 'Saved.', count: 0 },
        form: (page) => page.getByRole('dialog').filter({ has: page.locator('form') }), sent: (body) => body.values, closes: true,
    },
    "a page's form": {
        open: async (page) => {
            await inSchema(page, () => {});
            await json(page, '**/api/pages/reports', (real) => ({ ...real, blocks: [{ type: 'form', name: 'plain', label: 'Plain', submit: 'Save', form: fields, values: {} }] }));
            await onPage('p/reports', 'Save')(page);
        },
        method: 'POST', url: /\/api\/pages\/reports\/forms\/plain$/, button: 'Save', done: { message: 'Saved.' }, form: main,
    },
    'the settings': {
        open: async (page) => {
            await inSchema(page, () => {});
            await json(page, '**/api/settings', () => ({ data: {}, form: fields }));
            await onPage('settings', 'Save')(page);
        },
        method: 'PATCH', url: /\/api\/settings$/, button: 'Save', done: { saved: true }, form: main,
    },
    'the profile': {
        open: async (page) => {
            await inSchema(page, () => {});
            await json(page, '**/api/profile', () => ({ data: {}, form: fields }));
            await onPage('profile', 'Save')(page);
        },
        method: 'PATCH', url: /\/api\/profile$/, button: 'Save', done: { saved: true }, form: main,
    },
};

type Answer = { status?: number; json: object };
const refused = (errors: Record<string, string>): Answer => ({
    status: 422,
    json: { message: 'The given data was invalid.', errors: Object.fromEntries(Object.entries(errors).map(([name, value]) => [name, [{ rule: 'message', value }]])) },
});

// answering has the form's requests answered by what answer gives, and keeps
// what each sent.
async function answering(page: Page, place: Place, answer: () => Answer | Promise<Answer>) {
    const sent: any[] = [];
    await page.route(place.url, async (route: Route) => {
        if (route.request().method() !== place.method) return route.fallback();
        const body = route.request().postDataJSON();
        sent.push(place.sent ? place.sent(body) : body);
        await route.fulfill(await answer());
    });
    return sent;
}

const behaviours: Record<string, (page: Page, place: Place) => Promise<void>> = {
    'goes to the first field that is refused': async (page, place) => {
        await answering(page, place, () => refused({ omega: 'Not this one.', filler1: 'Nor this.' }));
        await place.open(page);
        await input(page, 'omega').fill('x');
        await send(page, place);
        await expect(errorOf(page, 'filler1')).toHaveText('Nor this.');
        await expect(errorOf(page, 'omega')).toHaveText('Not this one.');
        await expect(input(page, 'filler1')).toBeFocused();
        await expect(input(page, 'filler1')).toBeInViewport();
        await expect(input(page, 'omega')).toHaveValue('x');
    },
    'says where it can be seen that it was not saved': async (page, place) => {
        await answering(page, place, () => ({ status: 422, json: { message: 'The stock is being counted.', errors: {} } }));
        await place.open(page);
        await input(page, 'omega').fill('x');
        await send(page, place);
        const said = page.getByText('The stock is being counted.');
        await expect(said).toBeVisible();
        await expect(said).toBeInViewport();
        await expect(input(page, 'omega')).toHaveValue('x');
    },
    'is sent again once it is put right': async (page, place) => {
        const answers = [refused({ alpha: 'Too short.' }), { json: place.done }];
        const sent = await answering(page, place, () => answers.shift()!);
        await place.open(page);
        await input(page, 'alpha').fill('a');
        await send(page, place);
        await expect(errorOf(page, 'alpha')).toHaveText('Too short.');
        await input(page, 'alpha').fill('abc');
        await send(page, place);
        await expect.poll(() => sent.map((values) => values.alpha)).toEqual(['a', 'abc']);
        await expect(errorOf(page, 'alpha')).toHaveCount(0);
    },
    'keeps what is typed while it is sent': async (page, place) => {
        let go = () => {};
        const gate = new Promise<void>((resolve) => (go = resolve));
        const sent = await answering(page, place, async () => {
            await gate;
            return { json: place.done };
        });
        await place.open(page);
        await input(page, 'alpha').fill('first');
        await send(page, place);
        await expect.poll(() => sent.length).toBe(1);
        await input(page, 'omega').fill('typed since');
        go();
        await toast(page, /\S/);
        await expect(input(page, 'omega')).toHaveValue('typed since');
        // And it is still to be saved.
        await asksBefore(page, () => leave(page, place));
    },
    'is sent once, however often its button is pressed': async (page, place) => {
        let go = () => {};
        const gate = new Promise<void>((resolve) => (go = resolve));
        const sent = await answering(page, place, async () => {
            await gate;
            return { json: place.done };
        });
        await place.open(page);
        await input(page, 'omega').fill('x');
        const button = place.form(page).getByRole('button', { name: place.button, exact: true });
        // As fast as a person can, which a click of the test's would wait out.
        await button.evaluate((el: HTMLElement) => {
            el.click();
            return new Promise<void>((resolve) => setTimeout(() => resolve(el.click()), 60));
        });
        await input(page, 'omega').press('Enter');
        await expect.poll(() => sent.length).toBe(1);
        await page.waitForTimeout(300);
        expect(sent).toHaveLength(1);
        go();
    },
    'asks before it is left': async (page, place) => {
        await place.open(page);
        await input(page, 'omega').fill('x');
        await asksBefore(page, () => leave(page, place));
        await expect(input(page, 'omega')).toHaveValue('x');
    },
    'shows the whole list of a picker': async (page, place) => {
        await page.route(/\/options\/owner_id/, (route) => route.fulfill({ json: { data: Array.from({ length: 6 }, (_, i) => ({ value: i + 1, label: `Person ${i + 1}` })) } }));
        await place.open(page);
        await place.form(page).getByRole('button', { name: 'Owner' }).click();
        const last = page.getByRole('option', { name: 'Person 6' });
        await expect(last).toBeVisible();
        // A box that hides what hangs over its edge can be scrolled by a test
        // and not by a person: none around the list may hold more than it shows,
        // but for the width of its border.
        const cut = await last.evaluate((el) => {
            const boxes: string[] = [];
            for (let box = el.parentElement; box; box = box.parentElement) {
                if (/hidden|clip/.test(getComputedStyle(box).overflowY) && box.scrollHeight > box.clientHeight + 4) boxes.push(box.className);
            }
            return boxes;
        });
        expect(cut).toEqual([]);
        await last.click();
        await expect(place.form(page).getByRole('button', { name: 'Owner' })).toContainText('Person 6');
    },
    'takes a text in each language': async (page, place) => {
        const sent = await answering(page, place, () => ({ json: place.done }));
        await place.open(page);
        await input(page, 'title').fill('Mug');
        await page.getByRole('radiogroup', { name: 'Content in' }).getByRole('radio', { name: 'tr' }).click({ timeout: 5_000 });
        await input(page, 'title').fill('Kupa');
        await send(page, place);
        await expect.poll(() => sent[0]?.title).toEqual({ en: 'Mug', tr: 'Kupa' });
    },
    'shows a field once another opens it': async (page, place) => {
        await place.open(page);
        await expect(input(page, 'waiting')).toHaveCount(0);
        await input(page, 'omega').fill('open');
        await expect(input(page, 'waiting')).toBeVisible();
    },
};

const input = (page: Page, name: string) => page.locator(`#field-${name}`);
const errorOf = (page: Page, name: string) => page.locator(`#field-${name}-error`);
const send = (page: Page, place: Place) => place.form(page).getByRole('button', { name: place.button, exact: true }).click();
const leave = (page: Page, place: Place) => (place.closes ? page.keyboard.press('Escape') : menu(page));
const menu = (page: Page) => page.getByRole('navigation', { name: 'Menu' }).getByRole('link', { name: 'Activity' }).click();

// asksBefore leaves, says no to the question and stays.
async function asksBefore(page: Page, leave: () => Promise<void>) {
    const asked = page.waitForEvent('dialog', { timeout: 5_000 });
    const left = leave();
    const question = await asked;
    expect(question.message()).toContain('You have unsaved changes.');
    await question.dismiss();
    await left;
}

// apart are the behaviours that a form cannot have, with why.
const apart: Record<string, string> = {
    'an action keeps what is typed while it is sent': 'it has run, and its dialog closes',
};

test.beforeEach(({ page }) => signIn(page, accounts.admin));

for (const [name, place] of Object.entries(places)) {
    for (const [does, ask] of Object.entries(behaviours)) {
        test(`every form: ${name} ${does}`, async ({ page }) => {
            test.skip(!!apart[`${name} ${does}`], apart[`${name} ${does}`]);
            await ask(page, place);
        });
    }
}
