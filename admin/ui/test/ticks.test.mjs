import assert from 'node:assert/strict';
import { test } from 'node:test';

import { niceTicks } from '../src/ticks.ts';

test('counts get whole steps', () => {
    assert.deepEqual(niceTicks(2, true), [0, 1, 2]);
    assert.deepEqual(niceTicks(1, true), [0, 1]);
    assert.deepEqual(niceTicks(2), [0, 0.5, 1, 1.5, 2]);
});

test('round steps up to at least the highest value', () => {
    assert.deepEqual(niceTicks(37, true), [0, 10, 20, 30, 40]);
    assert.deepEqual(niceTicks(0), [0, 1]);
});
