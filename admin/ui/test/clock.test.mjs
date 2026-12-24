// The clock a form is filled in on. A slip here saves an appointment hours
// off, so it is asked in zones on both sides of UTC and over a clock change.
import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';

import { clockOf, momentOf } from '../src/clock.ts';

const home = process.env.TZ;
const zone = (name) => { process.env.TZ = name; };
afterEach(() => { if (home === undefined) delete process.env.TZ; else process.env.TZ = home; });

test('a box shows a moment on the user\'s clock', () => {
    zone('Europe/Istanbul');
    assert.equal(clockOf('2026-12-24T07:20:00Z'), '2026-12-24T10:20');
    assert.equal(clockOf('2026-12-24T10:20:00+03:00'), '2026-12-24T10:20');
    assert.equal(clockOf('2026-12-24T22:30:15.123456Z'), '2026-12-25T01:30');
    zone('America/New_York');
    assert.equal(clockOf('2026-12-24T03:20:00Z'), '2026-12-23T22:20');
});

test('what is typed is sent as that moment', () => {
    zone('Europe/Istanbul');
    assert.equal(momentOf('2026-12-24T10:20'), '2026-12-24T07:20:00Z');
    assert.equal(momentOf('2026-12-24 10:20'), '2026-12-24T07:20:00Z');
    zone('America/New_York');
    assert.equal(momentOf('2026-12-24T10:20'), '2026-12-24T15:20:00Z');
});

test('a day alone, from a calendar\'s link, is its start here', () => {
    zone('Europe/Istanbul');
    assert.equal(momentOf('2026-12-24'), '2026-12-23T21:00:00Z');
    assert.equal(clockOf('2026-12-24'), '2026-12-24T00:00');
});

test('a value nobody touched goes back as it came', () => {
    zone('Europe/Istanbul');
    for (const v of ['2026-12-24T07:20:41.123456Z', '2026-12-24T10:20:41+03:00', '2026-12-24T10:20:41+0300']) assert.equal(momentOf(v), v);
});

test('summer time counts, and what is typed is what is shown', () => {
    zone('Europe/Amsterdam');
    assert.equal(momentOf('2026-07-01T09:30'), '2026-07-01T07:30:00Z');
    assert.equal(momentOf('2026-12-01T09:30'), '2026-12-01T08:30:00Z');
    for (const typed of ['2026-03-29T01:59', '2026-03-29T03:00', '2026-10-25T02:30', '2026-10-25T03:00', '0026-12-24T10:20']) {
        assert.equal(clockOf(momentOf(typed)), typed);
    }
});

test('what is no time stays for the server to refuse, and an empty box is empty', () => {
    assert.equal(momentOf('soon'), 'soon');
    assert.equal(clockOf('soon'), '');
    for (const v of ['', null, undefined]) {
        assert.equal(momentOf(v), '');
        assert.equal(clockOf(v), '');
    }
});
