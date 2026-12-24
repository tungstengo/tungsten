import assert from 'node:assert/strict';
import { test } from 'node:test';

import { parentIn, parentParam, setParent } from '../src/parent.ts';

test('the parent survives the page address, whatever its id holds', () => {
    for (const id of ['3', 'a/b', '50% off', 'ü&x=1']) {
        const parent = { slug: 'customers', id, foreignKey: 'billed_to' };
        const q = new URLSearchParams();
        q.set('_parent', parentParam(parent));
        assert.deepEqual(parentIn(`?${q}`), parent);
    }
});

test('an address without a whole parent has none', () => {
    for (const search of ['', '?_parent=', '?_parent=customers', '?_parent=customers/3', '?_parent=customers//billed_to', '?_parent=a/b/c/d']) {
        assert.equal(parentIn(search), undefined);
    }
    assert.deepEqual(parentIn('?_parent=customers/50%25/x'), { slug: 'customers', id: '50%', foreignKey: 'x' });
});

test('a request names the column as well', () => {
    const q = new URLSearchParams();
    setParent(q, { slug: 'customers', id: '3', foreignKey: 'billed_to' });
    assert.equal(q.toString(), 'parent=customers&parent_id=3&parent_by=billed_to');
});
