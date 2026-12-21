import assert from 'node:assert/strict';
import { test } from 'node:test';

import { idleState } from '../src/idle.ts';

const minute = 60_000;
const timeout = 15 * minute;

test('a user at work in a quiet page is told to the server once a minute', () => {
    assert.equal(idleState(10 * minute, 9.5 * minute, 8 * minute, timeout), 'ping');
    assert.equal(idleState(10 * minute, 9.5 * minute, 9.8 * minute, timeout), 'wait');
});

test('a user away says nothing to the server', () => {
    assert.equal(idleState(10 * minute, 2 * minute, 3 * minute, timeout), 'wait');
});

test('a page left alone past the timeout reloads, a little after the server', () => {
    assert.equal(idleState(15 * minute, 0, 0, timeout), 'wait');
    assert.equal(idleState(15 * minute + 5_000, 0, 0, timeout), 'reload');
});
