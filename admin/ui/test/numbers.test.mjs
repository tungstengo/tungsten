import assert from 'node:assert/strict';
import { readdirSync } from 'node:fs';
import { test } from 'node:test';

// The number of a list's records stands over the list and under it: "9.040
// kayıt" beside "1–25 / 9040" reads as two numbers.
test('every language writes a list\'s total one way', async () => {
    const files = readdirSync(new URL('../src/locales/', import.meta.url)).filter((f) => f.endsWith('.ts'));
    assert.ok(files.length >= 7, files.join());
    for (const file of files) {
        const [t] = Object.values(await import(`../src/locales/${file}`));
        const total = t.records(12040).match(/[\p{Nd}][\p{Nd}\p{P}\p{Zs}]*[\p{Nd}]/u)?.[0];
        assert.ok(total && total.length === 6, `${file}: ${t.records(12040)}`);
        assert.ok(t.showing(12001, 12025, 12040).includes(total), `${file}: ${t.showing(12001, 12025, 12040)}, and over the list ${total}`);
    }
});
