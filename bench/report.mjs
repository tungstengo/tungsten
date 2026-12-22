// Turns the results of bench/linux/run.sh into Markdown tables:
//
//   node bench/report.mjs bench/data/linux
//
// In GitHub Actions the tables also go to the run's summary page.

import { appendFileSync, existsSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const dir = process.argv[2] ?? join(import.meta.dirname, 'data', 'linux');
const read = (name) => {
    const file = join(dir, name);
    return existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : null;
};
const setup = read('setup.json') ?? {};
const names = { go: 'Tungsten', filament: 'Filament (FPM)', octane: 'Filament (Octane)' };
const targets = Object.keys(names).filter((t) => read(`${t}.json`));
const vus = String(setup.vus ?? '1 10 50 100').split(/\s+/).filter(Boolean);

const lines = [];
const row = (cells) => lines.push(`| ${cells.join(' | ')} |`);
const head = (cells) => {
    row(cells);
    row(cells.map((_, i) => (i === 0 ? '---' : '---:')));
};

lines.push(`## Benchmark: ${setup.rows ?? '?'} companies, ${setup.cpus ?? '?'} CPUs, ${setup.go ?? ''}, PHP ${setup.php ?? ''}, Filament ${setup.filament ?? ''}`, '');
if (setup.cpu) lines.push(`${setup.cpu}, commit ${setup.commit ?? '?'}`, '');
lines.push('### In the browser (median ms, 90th percentile in brackets)', '');
head(['', ...targets.map((t) => names[t])]);
const scenarios = ['Open list (warm cache)', 'Search "Oak Dental"', 'Sort by name', 'Open edit form'];
for (const s of scenarios) {
    row([s, ...targets.map((t) => {
        const r = read(`${t}.json`)?.[s];
        return r ? `${r.median} (${r.p90})` : '';
    })]);
}
row(['First visit, empty cache', ...targets.map((t) => {
    const c = read(`${t}.json`)?.cold;
    return c ? `${c.ms} ms, ${c.kb} KB` : '';
})]);

// What each page asks the server for besides static files; load.js sends the
// same.
if (targets.some((t) => read(`${t}.json`)?.requests)) {
    lines.push('', '### Requests to the server, static files left out', '');
    head(['', ...targets.map((t) => names[t])]);
    for (const [page, label] of [['list', 'Open list'], ['edit', 'Open edit form'], ['save', 'Save the form']]) {
        row([label, ...targets.map((t) => read(`${t}.json`)?.requests?.[page]?.length ?? '')]);
    }
}

const ms = (t) => (t ? `${Math.round(t.med)} / ${Math.round(t['p(99)'])}` : '–');
// Rates are counts over the load itself: k6's own rate also counts the
// setup, where every user signs in, and so falls as users are added.
const seconds = Number.parseFloat(setup.duration ?? '20') * (String(setup.duration ?? '').endsWith('m') ? 60 : 1);
const perSecond = (c) => Math.round((c?.count ?? 0) / seconds);
const load = (t, v) => read(`${t}-load-${v}.json`)?.metrics;

lines.push('', '### Under load: pages per second (saves per second)', '');
head(['Users', ...targets.map((t) => names[t])]);
for (const v of vus) {
    row([v, ...targets.map((t) => {
        const m = load(t, v);
        if (!m) return '';
        const failed = m.pages_failed?.count ?? 0;
        return `${perSecond(m.pages_served)}/s (${perSecond(m.saves)}/s)${failed ? ` · ${failed} failed` : ''}`;
    })]);
}
for (const [step, metric] of [['open the list', 'page_list'], ['open a form', 'page_edit'], ['save a form', 'page_save']]) {
    lines.push('', `### Under load: ${step}, median / 99th percentile ms`, '');
    head(['Users', ...targets.map((t) => names[t])]);
    for (const v of vus) row([v, ...targets.map((t) => ms(load(t, v)?.[metric]))]);
}

lines.push('', '### Memory after the load (Pss: memory shared between processes counted once)', '');
head(['', ...targets.map((t) => names[t])]);
row(['Server processes', ...targets.map((t) => `${read(`${t}-memory.json`)?.rss_mb ?? '?'} MB`)]);

const md = lines.join('\n') + '\n';
process.stdout.write(md);
writeFileSync(join(dir, 'report.md'), md);
if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, md);
