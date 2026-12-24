import assert from 'node:assert/strict';
import { test } from 'node:test';

import { listed, phoneMenu } from '../src/listed.ts';

const orders = { slug: 'orders' };
const lines = { slug: 'lines', unlisted: true };
const rooms = { slug: 'rooms', unlisted: true };

test('a resource kept out of the menu is not listed', () => {
    assert.deepEqual(listed([orders, lines, rooms]), [orders]);
});

test("a phone's picker names the page it stands on", () => {
    assert.deepEqual(phoneMenu([orders, lines, rooms], lines), [orders, lines]);
    assert.deepEqual(phoneMenu([orders, lines, rooms], orders), [orders]);
    assert.deepEqual(phoneMenu([orders, lines, rooms]), [orders]);
});
