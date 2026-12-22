import assert from 'node:assert/strict';
import { test } from 'node:test';

import { aliveEvery, idleClock } from '../src/idle.ts';

const second = 1000;
const minute = 60 * second;

// run plays a session second by second against a server that signs out
// after timeoutMs without a word: the page's timer ticks every 15 seconds
// (sooner for a short timeout) and types(t) says when the user does
// something. It tells when the server signed the user out, when the page
// reloaded, and how many words were sent.
function run(timeoutMs, untilMs, types) {
    let t = 0;
    let heard = 0;
    let pings = 0;
    let out;
    let reloaded;
    const clock = idleClock(
        timeoutMs,
        () => t,
        () => {
            if (out !== undefined) return;
            pings++;
            heard = t;
        },
        () => {
            reloaded ??= t;
        },
    );
    const every = Math.min(15 * second, aliveEvery(timeoutMs));
    for (t = second; t <= untilMs && reloaded === undefined; t += second) {
        if (out === undefined && t - heard > timeoutMs) out = t;
        if (types(t)) clock.input();
        if (t % every === 0) clock.tick();
    }
    return { out, reloaded, pings };
}

test('someone typing is never signed out, however short the timeout', () => {
    for (const timeout of [minute, 2 * minute, 15 * minute]) {
        const r = run(timeout, 40 * minute, (t) => t % (4 * second) === 0);
        assert.equal(r.out, undefined, `${timeout / minute} min`);
        assert.equal(r.reloaded, undefined);
    }
});

test('one key just before the timeout keeps the session', () => {
    const at = 14 * minute + 50 * second;
    const r = run(15 * minute, 16 * minute, (t) => t === at);
    assert.equal(r.out, undefined);
});

test('a key soon after the last word to the server still counts', () => {
    // At 0:30 it is too soon to tell the server; a tick does it later, so
    // coming back at 15:20, within 15 minutes of that key, is in time.
    const r = run(15 * minute, 16 * minute, (t) => t === 30 * second || t === 15 * minute + 20 * second);
    assert.equal(r.out, undefined);
});

test('a user away is signed out, and then the page reloads', () => {
    for (const timeout of [minute, 15 * minute]) {
        const r = run(timeout, 40 * minute, () => false);
        assert.equal(r.pings, 0);
        assert.ok(r.out > timeout && r.reloaded > r.out, JSON.stringify(r));
        assert.ok(r.reloaded <= timeout + 20 * second, JSON.stringify(r));
    }
});

test('a busy user tells the server at most once a minute', () => {
    const r = run(15 * minute, 30 * minute, () => true);
    assert.ok(r.pings <= 30, `${r.pings} pings`);
});

test('a touch after the timeout, as on waking a laptop, does not start over', () => {
    let t = 0;
    const did = [];
    const clock = idleClock(15 * minute, () => t, () => did.push('ping'), () => did.push('reload'));
    t = 2 * 60 * minute;
    clock.input();
    clock.input();
    assert.deepEqual(did, ['reload', 'reload']);
});
