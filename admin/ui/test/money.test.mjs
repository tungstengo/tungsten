// Money travels in minor units; toMinor is what turns the user's typing
// into the number the server stores, so a slip here is a wrong price.
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { amountParam, amountText, formatMoney, minorDigits, toMinor } from '../src/money.ts';

test('minorDigits follows the currency', () => {
    assert.equal(minorDigits('EUR'), 2);
    assert.equal(minorDigits('JPY'), 0);
    assert.equal(minorDigits('KWD'), 3);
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
