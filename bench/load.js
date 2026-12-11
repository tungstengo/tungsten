// Load test for one panel with k6: VUS users at once, each opening the
// company list and an edit form, again and again, for DURATION. A page
// counts as served when every request it needs answers 200:
//
//   go:               GET /admin/r/companies (the shell carries the list's
//                     first answer), GET /admin/r/companies/{id}/edit and
//                     GET /admin/api/r/companies/{id} (the form's record)
//   filament, octane: GET /admin/companies, GET /admin/companies/{id}/edit
//                     (Livewire renders each page on the server)
//
// The browser's static files are left out: both serve them cached for a
// year. Every user shares the session bench/measure.mjs signed in with.
//
//   k6 run -e TARGET=go -e BASE=http://127.0.0.1:8001/admin -e COOKIES=bench/data/go-cookies.txt \
//          -e VUS=50 -e DURATION=20s bench/load.js

import http from 'k6/http';
import { check } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const target = __ENV.TARGET;
const base = __ENV.BASE;
const cookie = open(__ENV.COOKIES).trim();
const ids = (__ENV.IDS ?? '1,2,3,4,5,6,7,8,9,10').split(',');

export const options = {
    vus: Number(__ENV.VUS ?? 10),
    duration: __ENV.DURATION ?? '20s',
    summaryTrendStats: ['med', 'p(95)', 'p(99)', 'max'],
    discardResponseBodies: true,
};

const pages = {
    go: {
        list: () => ['/r/companies'],
        edit: (id) => [`/r/companies/${id}/edit`, `/api/r/companies/${id}`],
    },
    filament: {
        list: () => ['/companies'],
        edit: (id) => [`/companies/${id}/edit`],
    },
};
pages.octane = pages.filament;

const listPage = new Trend('page_list', true);
const editPage = new Trend('page_edit', true);
const served = new Counter('pages_served');
const failed = new Counter('pages_failed');

function open_(name, paths, trend) {
    const start = Date.now();
    let ok = true;
    for (const p of paths) {
        const res = http.get(base + p, {
            headers: { Cookie: cookie, Accept: p.includes('/api/') ? 'application/json' : 'text/html' },
            redirects: 0,
            tags: { page: name },
        });
        ok = check(res, { [`${name} 200`]: (r) => r.status === 200 }) && ok;
    }
    trend.add(Date.now() - start);
    (ok ? served : failed).add(1);
}

export default function () {
    open_('list', pages[target].list(), listPage);
    open_('edit', pages[target].edit(ids[Math.floor(Math.random() * ids.length)]), editPage);
}
