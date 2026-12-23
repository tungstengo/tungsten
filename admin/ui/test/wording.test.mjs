import assert from 'node:assert/strict';
import { test } from 'node:test';

import { wording } from '../src/wording.ts';

const t = { gone: 'gone', notAllowed: 'no', tooLarge: 'big', tooMany: 'often', serverFailed: 'failed' };

test('a bare status becomes a sentence in the user\'s language', () => {
    for (const [status, message, said] of [
        [500, 'Server Error', 'failed'], [502, 'Bad Gateway', 'failed'], [503, 'Service Unavailable', 'failed'], [405, 'Method Not Allowed', 'failed'],
        // HTTP/2 has no status text, and a proxy's own page no message.
        [500, '', 'failed'], [502, undefined, 'failed'], [404, '', 'gone'], [413, '', 'big'], [429, '', 'often'],
        [404, 'Not Found', 'gone'], [403, 'Forbidden', 'no'], [403, 'This action is unauthorized.', 'no'],
    ])
        assert.equal(wording(status, message, t), said, `${status} ${message}`);
});

test('a message someone wrote stays', () => {
    for (const [status, message] of [[403, 'Paid orders cannot be deleted.'], [422, 'Bu değerlerle bir kayıt zaten var.'], [500, 'sql: no such column: price'], [404, 'No such order.']])
        assert.equal(wording(status, message, t), message);
});
