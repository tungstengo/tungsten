// Load test for one panel with k6: VUS users at once, each signed in as a
// user of their own (bench1@example.com and on, bench/linux/users.sql),
// opening the company list and an edit form again and again for DURATION,
// and saving the form one time in SAVE_EVERY.
//
// Each step does what the panel's own page does, with no shortcut:
//
//   sign in   go: GET the sign-in page, POST /admin/api/login with its CSRF token
//             filament, octane: GET /admin/login, then Livewire's update call
//             with the form's snapshot ("authenticate")
//   list      go: GET /admin/r/companies (the page carries the list's first answer)
//             filament, octane: GET /admin/companies (Livewire renders the table)
//   edit      go: GET /admin/r/companies/{id}/edit and GET /admin/api/r/companies/{id}
//             filament, octane: GET /admin/companies/{id}/edit
//   save      go: PATCH /admin/api/r/companies/{id} with a new phone number
//             filament, octane: Livewire's update call with the form's snapshot ("save")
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
function snapshot(html, component) {
    for (const m of html.matchAll(/wire:snapshot="([^"]*)"/g)) {
        const s = unescape(m[1]);
        if (JSON.parse(s).memo.name.includes(component)) return s;
    }
    return null;
}

// livewire calls a method of a component on the page, as Livewire's script
// does, and returns the component's new snapshot.
function livewire(page, component, updates, method, params) {
    const snap = snapshot(page.body, component);
    const uri = attr(page.body, 'data-update-uri');
    const token = attr(page.body, 'data-csrf');
    if (!snap || !uri || !token) return null;
    const res = http.post(origin + unescape(uri), JSON.stringify({
        _token: token,
        components: [{ snapshot: snap, updates, calls: [{ path: '', method, params: [] }] }],
    }), { ...params, headers: { ...params.headers, 'Content-Type': 'application/json', 'X-Livewire': 'true' } });
    if (res.status !== 200) return { res };
    return { res, snap: JSON.parse(JSON.parse(res.body).components[0].snapshot) };
}

// signIn signs user n in with a jar of their own and returns its cookies.
function signIn(n) {
    const jar = new http.CookieJar();
    const email = `bench${n}@example.com`;
    // Each user comes from an address of their own, as real visitors do:
    // Filament limits sign-ins per address (the benchmark app trusts the
    // header); Tungsten per email and address.
    const headers = { 'X-Forwarded-For': `10.${(n >> 16) & 255}.${(n >> 8) & 255}.${n & 255}` };
    if (filament) {
        const page = http.get(`${base}/login`, { jar, headers });
        const out = livewire(page, 'login', { 'data.email': email, 'data.password': 'password' }, 'authenticate', { jar, headers });
        if (!out?.snap || Object.keys(out.snap.memo.errors ?? {}).length) throw new Error(`${email} could not sign in to Filament: ${out?.res?.status}`);
    } else {
        const page = http.get(`${base}/login`, { jar, headers });
        const res = http.post(`${base}/api/login`, JSON.stringify({ email, password: 'password' }), {
            jar, headers: { ...headers, 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-TOKEN': meta(page.body, 'csrf-token') },
        });
        if (res.status !== 200) throw new Error(`${email} could not sign in to Tungsten: ${res.status} ${res.body}`);
    }
    const cookies = {};
    for (const [name, values] of Object.entries(jar.cookiesForURL(base))) cookies[name] = values[0];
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

const get = (path, name, accept = 'text/html') => {
    const res = http.get(base + path, { headers: { Accept: accept }, redirects: 0, tags: { page: name } });
    check(res, { [`${name} 200`]: (r) => r.status === 200 });
    return res;
};

let iteration = 0;

export default function (data) {
    if (iteration === 0) {
        // This user's own session, signed in during setup.
        const jar = http.cookieJar();
        for (const [name, value] of Object.entries(data.sessions[__VU - 1])) jar.set(origin, name, value);
    }
    iteration++;
    const id = ids[Math.floor(Math.random() * ids.length)];

    timed(listPage, () => get(filament ? '/companies' : '/r/companies', 'list').status === 200);

    let edit;
    timed(editPage, () => {
        edit = get(filament ? `/companies/${id}/edit` : `/r/companies/${id}/edit`, 'edit');
        if (filament) return edit.status === 200;
        return edit.status === 200 && get(`/api/r/companies/${id}`, 'edit', 'application/json').status === 200;
    });

    if (iteration % saveEvery !== 0 || edit.status !== 200) return;
    const phone = `+44 20 555 ${1000 + Math.floor(Math.random() * 9000)}`;
    const ok = timed(savePage, () => {
        if (filament) {
            const out = livewire(edit, 'edit-company', { 'data.phone': phone }, 'save', { tags: { page: 'save' } });
            return check(out?.res, { 'save 200': (r) => r?.status === 200 }) && Object.keys(out.snap?.memo.errors ?? {}).length === 0;
        }
        const res = http.patch(`${base}/api/r/companies/${id}`, JSON.stringify({ phone }), {
            headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-TOKEN': meta(edit.body, 'csrf-token') },
            tags: { page: 'save' },
        });
        return check(res, { 'save 200': (r) => r.status === 200 });
    });
    if (ok) saves.add(1);
}
