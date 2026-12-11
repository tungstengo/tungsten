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

lines.push(`## Benchmark: ${setup.rows ?? '?'} companies, ${setup.cpus ?? '?'} CPUs, ${setup.go ?? ''}, PHP ${setup.php ?? ''}`, '');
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

lines.push('', '### Under load (pages served per second; list and edit page median / p99 ms)', '');
head(['Users', ...targets.map((t) => names[t])]);
for (const v of vus) {
    row([v, ...targets.map((t) => {
        const m = read(`${t}-load-${v}.json`)?.metrics;
        if (!m) return '';
        const rate = Math.round(m.pages_served?.rate ?? 0);
        const failed = m.pages_failed?.count ?? 0;
        const list = m.page_list ?? {};
        const edit = m.page_edit ?? {};
        return `${rate}/s · ${Math.round(list.med)} / ${Math.round(list['p(99)'])} · ${Math.round(edit.med)} / ${Math.round(edit['p(99)'])}${failed ? ` · ${failed} failed` : ''}`;
    })]);
}

lines.push('', '### Memory after the load (Pss: memory shared between processes counted once)', '');
head(['', ...targets.map((t) => names[t])]);
row(['Server processes', ...targets.map((t) => `${read(`${t}-memory.json`)?.rss_mb ?? '?'} MB`)]);

const md = lines.join('\n') + '\n';
process.stdout.write(md);
writeFileSync(join(dir, 'report.md'), md);
if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, md);
