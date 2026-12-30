import assert from 'node:assert/strict';
import { test } from 'node:test';
import * as React from 'react';

import { installAdmin, setHost } from '../src/extensions.tsx';

// What an app's own scripts and the plugins find on window.Admin. A script
// is not compiled against the panel, so nothing else says when one of these
// changes: a name may be added here, never changed or taken away.
test('window.Admin keeps the names it was released with', () => {
    globalThis.window ??= {};
    installAdmin('tr', '/admin');
    const { Admin } = window;
    const kinds = Object.fromEntries(Object.entries(Admin).map(([name, value]) => [name, typeof value]));
    assert.deepEqual(kinds, {
        version: 'number',
        React: 'object',
        h: 'function',
        locale: 'string',
        path: 'string',
        register: 'function',
        request: 'function',
        navigate: 'function',
        notify: 'function',
    });
    assert.ok(Admin.version >= 2, 'a script asks for version >= 2');
    assert.equal(Admin.React, React);
    assert.equal(Admin.h, React.createElement);
    assert.deepEqual([Admin.locale, Admin.path], ['tr', '/admin']);

    const Stars = () => null;
    for (const kind of ['field', 'column', 'widget']) Admin.register(kind, 'stars', Stars);
    assert.throws(() => Admin.register('page', 'stars', Stars), /kind must be one of/);

    const told = [];
    setHost({ navigate: (to) => told.push(['navigate', to]), notify: (text) => told.push(['notify', text]) });
    Admin.navigate('/admin/r/posts');
    Admin.notify('Saved');
    assert.deepEqual(told, [
        ['navigate', '/admin/r/posts'],
        ['notify', 'Saved'],
    ]);
});

test('Admin.request sends the method and the body to the address', async () => {
    globalThis.window ??= {};
    installAdmin('en', '/admin');
    const asked = [];
    const was = globalThis.fetch;
    globalThis.fetch = async (url, init) => {
        asked.push([init.method, String(url), init.body]);
        return new Response('{"ok":true}', { status: 200, headers: { 'Content-Type': 'application/json' } });
    };
    try {
        assert.deepEqual(await window.Admin.request('POST', '/admin/plugins/x', { a: 1 }), { ok: true });
    } finally {
        globalThis.fetch = was;
    }
    assert.deepEqual(asked, [['POST', '/admin/plugins/x', '{"a":1}']]);
});
