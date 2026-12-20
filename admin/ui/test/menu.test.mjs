import assert from 'node:assert/strict';
import { test } from 'node:test';

import { nextItem } from '../src/menu.ts';

test('the arrow keys move between menu items and wrap at the ends', () => {
    assert.equal(nextItem('ArrowDown', 0, 3), 1);
    assert.equal(nextItem('ArrowDown', 2, 3), 0);
    assert.equal(nextItem('ArrowUp', 0, 3), 2);
    assert.equal(nextItem('ArrowUp', 2, 3), 1);
    // From outside the items: down goes to the first, up to the last.
    assert.equal(nextItem('ArrowDown', -1, 3), 0);
    assert.equal(nextItem('ArrowUp', -1, 3), 2);
});

test('Home and End go to the first and last item; other keys move nothing', () => {
    assert.equal(nextItem('Home', 2, 3), 0);
    assert.equal(nextItem('End', 0, 3), 2);
    assert.equal(nextItem('a', 0, 3), undefined);
    assert.equal(nextItem('ArrowDown', -1, 0), undefined);
});
