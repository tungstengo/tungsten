// Money travels in minor units; toMinor is what turns the user's typing
// into the number the server stores, so a slip here is a wrong price.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { amountParam, amountText, formatMoney, minorDigits, toMinor } from '../src/money.ts';

test('minorDigits follows the currency', () => {
    assert.equal(minorDigits('EUR'), 2);
    assert.equal(minorDigits('JPY'), 0);
    assert.equal(minorDigits('KWD'), 3);
});

// The server keeps, exports, imports and filters by its own list. Where the
// browser went by Intl, 125000 forint typed in the form was exported as
// 1250.00 and imported as a hundred times as much.
test('minorDigits is the server\'s for every currency', () => {
    const go = readFileSync(new URL('../../internal/def/text.go', import.meta.url), 'utf8');
    const body = go.slice(go.indexOf('func MinorDigits('));
    const listed = new Map();
    for (const [, codes, digits] of body.matchAll(/case ((?:"[A-Z]{3}"(?:, )?)+):\s+return (\d)/g))
        for (const [code] of codes.matchAll(/[A-Z]{3}/g)) listed.set(code, Number(digits));
    assert.equal(listed.size, 24, 'the cases of MinorDigits were not read');
    for (const code of new Set([...Intl.supportedValuesOf('currency'), ...listed.keys()]))
        assert.equal(minorDigits(code), listed.get(code) ?? 2, code);
    assert.equal(minorDigits('jpy'), 0);
});

test('an amount people write whole is shown so, and keeps its hundredths', () => {
    assert.equal(toMinor('125000', 'HUF'), 12500000);
    assert.equal(formatMoney(12500000, 'HUF').replace(/\s/g, ' '), 'HUF 125,000');
    assert.equal(formatMoney(12500050, 'HUF').replace(/\s/g, ' '), 'HUF 125,000.50');
    assert.equal(amountText(12500000, 'HUF'), '125000');
    assert.equal(amountText(12500050, 'HUF'), '125000.50');
    assert.equal(amountParam('125000', 'HUF'), '125000.00');
});

test('three digits after a mark follow the language in dinar', () => {
    assert.equal(toMinor('25,000', 'KWD', '.'), 25000000);
    assert.equal(toMinor('25.000', 'KWD', '.'), 25000);
    assert.equal(toMinor('25,000', 'KWD', ','), 25000);
    assert.equal(toMinor('25.000', 'KWD', ','), 25000000);
    assert.equal(toMinor('1,234.500', 'KWD', '.'), 1234500);
    assert.equal(amountParam('25.000', 'KWD', '.'), '25.000');
    assert.equal(toMinor('about ten', 'KWD', '.'), 'about ten');
});

test('toMinor reads amounts in either decimal mark', () => {
    const cases = [
        ['12.50', 'EUR', 1250],
        ['12,5', 'EUR', 1250],
        ['12', 'EUR', 1200],
        ['.5', 'EUR', 50],
        ['-3.25', 'USD', -325],
        ['1 234,56', 'EUR', 123456],
        ["1'000", 'CHF', 100000],
        ['1500', 'JPY', 1500],
        ['1.234', 'KWD', 1234],
        ['  7 ', 'USD', 700],
    ];
    for (const [text, currency, want] of cases) assert.equal(toMinor(text, currency), want, `${text} ${currency}`);
});

test('amountParam writes an amount alike in every language', () => {
    for (const [text, currency, want] of [['12,5', 'EUR', '12.50'], ['1 234,56', 'EUR', '1234.56'], ['1500', 'JPY', '1500'], ['1.234', 'KWD', '1.234'], ['-3', 'USD', '-3.00'], ['', 'USD', ''], [' about ten ', 'USD', 'about ten']])
        assert.equal(amountParam(text, currency), want, `${text} ${currency}`);
});

test('toMinor hands back what it cannot read, for the server to name', () => {
    assert.equal(toMinor('', 'EUR'), null);
    assert.equal(toMinor('   ', 'EUR'), null);
    for (const [text, currency] of [
        ['12.505', 'EUR'],
        ['12.5', 'JPY'],
        ['abc', 'EUR'],
        ['1.2.3', 'EUR'],
        ['-', 'EUR'],
        ['1,234.56', 'EUR'],
    ]) {
        assert.equal(toMinor(text, currency), text.trim(), `${text} ${currency}`);
    }
});

test('amountText and toMinor agree', () => {
    for (const [minor, currency] of [
        [1250, 'EUR'],
        [-5, 'USD'],
        [1500, 'JPY'],
        [1234, 'KWD'],
        [0, 'EUR'],
    ]) {
        assert.equal(toMinor(amountText(minor, currency), currency), minor, `${minor} ${currency}`);
    }
});

test('formatMoney writes the currency, and nothing for no amount', () => {
    assert.equal(formatMoney(1250, 'EUR'), '€12.50');
    assert.equal(formatMoney('1500', 'JPY'), '¥1,500');
    assert.equal(formatMoney(null, 'EUR'), '');
    assert.equal(formatMoney('', 'EUR'), '');
    assert.equal(formatMoney('x', 'EUR'), '');
    // A code Intl refuses still shows the amount, with two decimals.
    assert.equal(formatMoney(1250, 'EURO'), '12.50');
});

test('formatMoney rounds to whole amounts when asked', () => {
    assert.equal(formatMoney(2500000, 'EUR', true), formatMoney(2500000, 'EUR').replace(/[.,]00(?=\D*$)/, ''));
    assert.ok(!/[.,]\d\d\D*$/.test(formatMoney(2500049, 'EUR', true)));
    assert.equal(formatMoney(2500050, 'EUR', true), formatMoney(2500100, 'EUR', true));
});

test('toMinor reads the digits Arabic and Persian keyboards type', () => {
    assert.equal(toMinor('١٢٫٥٠'), 1250);
    assert.equal(toMinor('١٬٢٣٤٫٥'), 123450);
    assert.equal(toMinor('۱۲'), 1200);
});

// Arabic writes a mark that sets the direction before a minus, and a box
// that was filled by the panel was refused as no amount.
test('a negative amount of an Arabic panel is read back', () => {
    const shown = new Intl.NumberFormat('ar', { minimumFractionDigits: 2, useGrouping: false, numberingSystem: 'latn' }).format(-12.5);
    assert.equal(shown, '\u200e-12.50');
    assert.equal(toMinor(shown, 'EUR'), -1250);
    assert.equal(toMinor('\u061c-12.500', 'KWD', '.'), -12500);
    assert.equal(toMinor('\u200f', 'EUR'), null);
});
