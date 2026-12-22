// Load test for one panel with k6: VUS users at once, each signed in as a
// user of their own (bench1@example.com and on, bench/linux/users.sql),
// opening the company list and an edit form again and again for DURATION,
// and saving the form one time in SAVE_EVERY.
//
// Each step sends every request the panel's own page sends, besides static
// files: bench/measure.mjs records them in a browser ("requests" in its
// results), and those after the page itself go out together, as the browser
// sends them:
//
//   sign in   go: GET the sign-in page, POST /admin/api/login with its CSRF token
//             filament, octane: GET /admin/login, then Livewire's update call
//             with the form's snapshot ("authenticate")
//   list      go: GET /admin/r/companies (it carries the first rows), then the
//             notifications, the saved views, the tab counts and the menu's totals
//             filament, octane: GET /admin/companies (Livewire renders the table)
//   edit      go: GET /admin/r/companies/{id}/edit, then the record, the
//             notifications and the menu's totals
//             filament, octane: GET /admin/companies/{id}/edit
//   save      go: PATCH /admin/api/r/companies/{id} with a new phone number, then
//             what the record's page, which opens after a save, asks for
//             filament, octane: Livewire's update call with the form's snapshot
//             ("save"), then the one that fetches the "Saved" notification
//
// A step counts when every request answers 200 and, for a save, the record
// is saved without a validation error. The browser's static files are left
// out: both serve them cached for a year.
//
//   k6 run -e TARGET=go -e BASE=http://127.0.0.1:8001/admin -e VUS=50 -e DURATION=20s bench/load.js

import http from 'k6/http';
import { check } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const target = __ENV.TARGET;
const base = __ENV.BASE;
const origin = base.replace(/^(https?:\/\/[^/]+).*$/, '$1');
const ids = (__ENV.IDS ?? '1,2,3,4,5,6,7,8,9,10').split(',');
const saveEvery = Number(__ENV.SAVE_EVERY ?? 4);
const vus = Number(__ENV.VUS ?? 10);
const filament = target !== 'go';

export const options = {
    vus,
    duration: __ENV.DURATION ?? '20s',
    setupTimeout: '10m',
    summaryTrendStats: ['med', 'p(95)', 'p(99)', 'max'],
};

const listPage = new Trend('page_list', true);
const editPage = new Trend('page_edit', true);
const savePage = new Trend('page_save', true);
const served = new Counter('pages_served');
const failed = new Counter('pages_failed');
const saves = new Counter('saves');

// meta, attr and snapshot read what a page's own script would.
const meta = (html, name) => (html.match(new RegExp(`<meta name="${name}" content="([^"]*)"`)) ?? [])[1];
const attr = (html, name) => (html.match(new RegExp(`${name}="([^"]*)"`)) ?? [])[1];
const unescape = (s) => s.replace(/&quot;/g, '"').replace(/&#039;/g, "'").replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&');
// Components go by name (filament.auth.pages.login) or, with Filament's
// caches on, by class (Filament\Auth\Pages\Login).
const plain = (name) => name.toLowerCase().replace(/[^a-z0-9]/g, '');
function snapshot(html, component) {
    for (const m of html.matchAll(/wire:snapshot="([^"]*)"/g)) {
        const s = unescape(m[1]);
        if (plain(JSON.parse(s).memo.name).includes(plain(component))) return s;
    }
    return null;
}

// livewire calls a method of a component on the page, as Livewire's script
// does, and returns the component's new snapshot.
function livewire(page, component, updates, method, opts, args = []) {
    const snap = snapshot(page.body, component);
    const uri = attr(page.body, 'data-update-uri');
    const token = attr(page.body, 'data-csrf');
    if (!snap || !uri || !token) return null;
    const res = http.post(unescape(uri).replace(/^(?=\/)/, origin), JSON.stringify({
        _token: token,
        components: [{ snapshot: snap, updates, calls: [{ method, params: args, metadata: {} }] }],
    }), { ...opts, headers: { ...opts.headers, 'Content-Type': 'application/json', 'X-Livewire': '1' } });
    if (res.status !== 200) return { res };
    return { res, snap: JSON.parse(JSON.parse(res.body).components[0].snapshot) };
}

// Cookies are kept by hand, not in k6's jar: in production the panels mark
// them Secure, and the jar does not send those over plain HTTP, as a
// browser does for 127.0.0.1.
const cookieHeader = (cookies) => Object.entries(cookies).map(([k, v]) => `${k}=${v}`).join('; ');
const keep = (cookies, res) => {
    for (const [name, list] of Object.entries(res.cookies ?? {})) if (list.length) cookies[name] = list[list.length - 1].value;
    return res;
};
// params gives a request the user's cookies and a jar of its own, so k6
// adds none, and the address it comes from.
let address = '';
const params = (cookies, extra = {}) => ({ ...extra, jar: new http.CookieJar(), redirects: 0, headers: { ...(address && { 'X-Forwarded-For': address }), ...extra.headers, Cookie: cookieHeader(cookies) } });

// signIn signs user n in and returns the session's cookies.
function signIn(n) {
    const cookies = {};
    const email = `bench${n}@example.com`;
    // Each user comes from an address of their own, as real visitors do:
    // Filament limits sign-ins per address (the benchmark app trusts the
    // header); Tungsten per email and address.
    const headers = { 'X-Forwarded-For': `10.${(n >> 16) & 255}.${(n >> 8) & 255}.${n & 255}` };
    const page = keep(cookies, http.get(`${base}/login`, params(cookies, { headers })));
    if (filament) {
        const out = livewire(page, 'login', { 'data.email': email, 'data.password': 'password' }, 'authenticate', params(cookies, { headers }));
        if (out?.res) keep(cookies, out.res);
        if (!out?.snap || Object.keys(out.snap.memo.errors ?? {}).length) throw new Error(`${email} could not sign in to Filament: ${out ? out.res.status : 'no form on the page'}`);
    } else {
        const res = keep(cookies, http.post(`${base}/api/login`, JSON.stringify({ email, password: 'password' }), params(cookies, {
            headers: { ...headers, 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-TOKEN': meta(page.body, 'csrf-token') },
        })));
        if (res.status !== 200) throw new Error(`${email} could not sign in to Tungsten: ${res.status} ${res.body}`);
    }
    // The session answers as signed in, or the run stops here.
    const probe = http.get(filament ? `${base}/companies` : `${base}/r/companies`, params(cookies));
    if (probe.status !== 200) throw new Error(`${email}: signed in, but the list answers ${probe.status} ${probe.headers.Location ?? ''}`);
    return cookies;
}

export function setup() {
    const sessions = [];
    for (let n = 1; n <= vus; n++) sessions.push(signIn(n));
    return { sessions };
}

function timed(trend, fn) {
    const start = Date.now();
    const ok = fn();
    trend.add(Date.now() - start);
    (ok ? served : failed).add(1);
    return ok;
}

let session = {};
let reported = 0;

const get = (path, name, accept = 'text/html') => {
    const res = http.get(base + path, params(session, { headers: { Accept: accept, 'Sec-Fetch-Dest': 'document' }, tags: { page: name } }));
    if (!check(res, { [`${name} 200`]: (r) => r.status === 200 }) && reported++ < 3) {
        console.warn(`VU ${__VU}: ${name} ${path} answered ${res.status} ${res.headers.Location ?? ''}`);
    }
    return res;
};

// getAll sends GETs of the panel's API at once and reports whether each
// answered 200.
const getAll = (name, paths) => http.batch(paths.map((path) => ['GET', base + path, null, params(session, { headers: { Accept: 'application/json' }, tags: { page: name } })])).map((res, i) => {
    const ok = check(res, { [`${name} 200`]: (r) => r.status === 200 });
    if (!ok && reported++ < 3) console.warn(`VU ${__VU}: ${name} ${paths[i]} answered ${res.status}`);
    return ok;
}).every(Boolean);

let iteration = 0;

export default function (data) {
    // This user's own session, signed in during setup.
    session = data.sessions[__VU - 1];
    iteration++;
    // Tungsten counts the menu's totals at most 60 times a minute for one
    // user at one address. A person does not reach that; a user here, who
    // opens a page every few milliseconds, does. So the address changes every
    // ten rounds, for both panels.
    const n = Math.floor(iteration / 10);
    address = `10.${__VU & 255}.${(n >> 8) & 255}.${n & 255}`;
    const id = ids[Math.floor(Math.random() * ids.length)];

    timed(listPage, () => {
        if (filament) return get('/companies', 'list').status === 200;
        return get('/r/companies', 'list').status === 200
            && getAll('list', ['/api/notifications', '/api/views?resource=companies', '/api/r/companies/counts', '/api/totals']);
    });

    let edit;
    timed(editPage, () => {
        edit = get(filament ? `/companies/${id}/edit` : `/r/companies/${id}/edit`, 'edit');
        if (filament) return edit.status === 200;
        return edit.status === 200 && getAll('edit', [`/api/r/companies/${id}`, '/api/notifications', '/api/totals']);
    });

    if (iteration % saveEvery !== 0 || edit.status !== 200) return;
    const phone = `+44 20 555 ${1000 + Math.floor(Math.random() * 9000)}`;
    const ok = timed(savePage, () => {
        if (filament) {
            const out = livewire(edit, 'edit-company', { 'data.phone': phone }, 'save', params(session, { tags: { page: 'save' } }));
            if (!check(out?.res, { 'save 200': (r) => r?.status === 200 }) || Object.keys(out.snap?.memo.errors ?? {}).length > 0) return false;
            // The answer names the notification's batch; a component of its
            // own then asks for it.
            const batch = JSON.parse(out.res.body).filamentNotificationBatch;
            const note = batch && livewire(edit, 'livewire.notifications', {}, 'pullNotifications', params(session, { tags: { page: 'save' } }), [[batch]]);
            return check(note?.res, { 'notification 200': (r) => r?.status === 200 });
        }
        const res = http.patch(`${base}/api/r/companies/${id}`, JSON.stringify({ phone }), params(session, {
            headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-TOKEN': meta(edit.body, 'csrf-token') },
            tags: { page: 'save' },
        }));
        return check(res, { 'save 200': (r) => r.status === 200 })
            && getAll('save', ['/api/totals', `/api/r/companies/${id}`, `/api/view/companies/${id}`, `/api/activity?resource=companies&record=${id}`]);
    });
    if (ok) saves.add(1);
}
