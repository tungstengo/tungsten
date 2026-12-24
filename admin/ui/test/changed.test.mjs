import assert from 'node:assert/strict';
import { test } from 'node:test';

import { changedFields } from '../src/changed.ts';

test('only what the user changed is named', () => {
    const before = { name: 'First', seats: 5, notes: '', live: false, tags: ['a', 'b'], title: { en: 'One' }, items: [{ sku: 'x', count: 1 }] };
    assert.deepEqual(changedFields(before, structuredClone(before)), []);
    assert.deepEqual(changedFields(before, { ...before, name: 'Second' }), ['name']);
    assert.deepEqual(changedFields(before, { ...before, live: true, seats: 6 }), ['seats', 'live']);
    assert.deepEqual(changedFields(before, { ...before, tags: ['b', 'a'] }), ['tags']);
    assert.deepEqual(changedFields(before, { ...before, tags: ['a', 'b', 'c'] }), ['tags']);
    assert.deepEqual(changedFields(before, { ...before, title: { en: 'One', tr: 'Bir' } }), ['title']);
    assert.deepEqual(changedFields(before, { ...before, items: [{ sku: 'x', count: 2 }] }), ['items']);
});

test('a value emptied or filled is a change, an empty one of another kind is not', () => {
    assert.deepEqual(changedFields({ name: 'First' }, { name: '' }), ['name']);
    assert.deepEqual(changedFields({ name: '' }, { name: '0' }), ['name']);
    assert.deepEqual(changedFields({ name: '', seats: null }, { name: null, seats: '' }), []);
    assert.deepEqual(changedFields({ photo: '' }, { photo: [] }), ['photo']);
    assert.deepEqual(changedFields({ title: { en: 'One', tr: '' } }, { title: { en: 'One' } }), []);
    assert.deepEqual(changedFields({ seats: 5 }, { seats: '5' }), []);
});

test('without the values it began with, everything counts as changed but what is empty', () => {
    assert.deepEqual(changedFields(undefined, { name: 'First', notes: '' }), ['name']);
});
