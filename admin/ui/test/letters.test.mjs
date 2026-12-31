import assert from 'node:assert/strict';
import { test } from 'node:test';

import { finder, slugify } from '../src/letters.ts';

test('a search finds a text in either case, whatever the browser speaks', () => {
    for (const [typed, text] of [
        ['invoices', 'Invoices'], ['INVOICES', 'invoices'], ['iptal', 'İptal'], ['İPTAL', 'iptal'], ['info', 'INFO'], ['İNFO', 'INFO'], ['ISTANBUL', 'İstanbul'],
        ['ısı', 'Isı'], ['ISI', 'ısı'], ['KIR', 'kır'], ['istanbul info', 'İstanbul Info'], ['şehir', 'ŞEHİR'], ['ÇAY', 'Çay'],
        ['über', 'ÜBER'], ['voi', 'Invoices'], ['  guests ', 'Guests'], ['', 'anything'],
    ])
        assert.equal(finder(typed)(text), true, `${typed} in ${text}`);
});

test('ı and i stay two letters, and a sign is only itself', () => {
    for (const [typed, text] of [['kır', 'kir'], ['kir', 'kır'], ['kır', 'KİR'], ['sir', 'sır'], ['a.c', 'abc'], ['(', 'x'], ['guests', 'Rooms']])
        assert.equal(finder(typed)(text), false, `${typed} in ${text}`);
});

test('an address keeps every letter of a name', () => {
    for (const [name, slug] of [
        ['Kardeşler Güzellik Salonu', 'kardesler-guzellik-salonu'], ['IĞDIR ışık İzmir', 'igdir-isik-izmir'], ['Große Straße', 'grosse-strasse'],
        ['Cœur de bœuf', 'coeur-de-boeuf'], ['Smørrebrød', 'smorrebrod'], ['Łódź', 'lodz'], ['ÆRØ Þór Đà', 'aero-thor-da'], ['São João & Co.', 'sao-joao-co'],
    ])
        assert.equal(slugify(name), slug);
});
