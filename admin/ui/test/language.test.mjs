import assert from 'node:assert/strict';
import { test } from 'node:test';

import { match } from '../src/language.ts';

const codes = ['en', 'de', 'es', 'fr', 'pt-BR', 'tr'];

test('a language tag finds the panel language it names', () => {
    assert.equal(match('de', codes), 'de');
    assert.equal(match('pt-BR', codes), 'pt-BR');
    assert.equal(match('pt-br', codes), 'pt-BR');
    assert.equal(match('TR', codes), 'tr');
});

test('another region of a language finds that language', () => {
    assert.equal(match('de-AT', codes), 'de');
    assert.equal(match('pt-PT', codes), 'pt-BR');
    assert.equal(match('pt', codes), 'pt-BR');
    assert.equal(match('en-US', codes), 'en');
    assert.equal(match('es-419', codes), 'es');
});

test('a language the panel does not speak finds nothing', () => {
    assert.equal(match('nl', codes), undefined);
    assert.equal(match('', codes), undefined);
    assert.equal(match(null, codes), undefined);
});
