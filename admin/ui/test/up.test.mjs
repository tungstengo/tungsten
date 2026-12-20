import assert from 'node:assert/strict';
import { test } from 'node:test';

import { upFrom } from '../src/up.ts';

test('a gone record leads to its list, whatever the browser history', () => {
    assert.equal(upFrom('/admin/r/products/7'), '/admin/r/products');
    assert.equal(upFrom('/admin/r/products/7/edit'), '/admin/r/products');
    assert.equal(upFrom('/panel/admin/r/products/7'), '/panel/admin/r/products');
});

test('anything else leads one level up', () => {
    assert.equal(upFrom('/admin/p/reports'), '/admin');
    assert.equal(upFrom('/admin/dashboards/abc'), '/admin/dashboards');
    assert.equal(upFrom('/admin'), '/');
});
