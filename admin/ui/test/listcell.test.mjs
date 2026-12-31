import assert from 'node:assert/strict';
import { test } from 'node:test';

import { withCell, withoutCell } from '../src/listCell.ts';

const page = () => ({ data: [{ id: 1, on: false, name: 'a' }, { id: 2, on: false, name: 'b' }], total: 2 });
const on = (p) => p.data.map((r) => r.on);

test('a refused value takes no other row back with it', () => {
    let list = withCell(page(), 1, 'on', true);
    list = withCell(list, 2, 'on', true);
    list = withoutCell(list, 1, 'on', true, false);
    assert.deepEqual(on(list), [false, true]);
    assert.equal(list.total, 2);
});

test('a value read since stays', () => {
    const read = withCell(page(), 1, 'name', 'from the server');
    assert.equal(withoutCell(read, 1, 'name', 'refused', 'a'), read);
    const gone = { ...page(), data: [] };
    assert.equal(withoutCell(gone, 1, 'on', true, false), gone);
    assert.equal(withCell(undefined, 1, 'on', true), undefined);
    assert.equal(withoutCell(undefined, 1, 'on', true, false), undefined);
});
