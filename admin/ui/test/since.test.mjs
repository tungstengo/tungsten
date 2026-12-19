import assert from 'node:assert/strict';
import { test } from 'node:test';

import { since } from '../src/since.ts';

const en = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });
const now = Date.parse('2026-12-19T12:00:00Z');
const at = (seconds) => new Date(now + seconds * 1000);

test('a few seconds ahead, from a clock behind the server, is now', () => {
    assert.equal(since(at(7), now, en), 'now');
    assert.equal(since(at(59), now, en), 'now');
});

test('the past reads as ago', () => {
    assert.equal(since(at(-7), now, en), '7 seconds ago');
    assert.equal(since(at(-3 * 86400), now, en), '3 days ago');
});

test('a real date ahead still reads as ahead', () => {
    assert.equal(since(at(2 * 3600), now, en), 'in 2 hours');
    assert.equal(since(at(3 * 86400), now, en), 'in 3 days');
});
