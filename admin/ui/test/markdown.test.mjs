// The markdown link rule is a security boundary: only http(s), mailto, an
// anchor and a path on this site may become a link. "//host" and "/\host"
// are other sites to a browser (it reads a backslash as a slash), and
// "javascript:" runs code. Runs with Node's own test runner and type
// stripping; no dependency and no build step.
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { renderMarkdown, safeHref } from '../src/markdown.ts';

test('safeHref keeps http(s), mailto, anchors and this site’s paths', () => {
    for (const href of [
        'https://example.com',
        'http://example.com/a?b=c',
        'HTTPS://EXAMPLE.COM',
        'mailto:someone@example.com',
        '#top',
        '/',
        '/admin/r/companies',
        '/path?filter[city]=Izmir',
    ]) {
        assert.equal(safeHref(href), true, href);
    }
});

test('safeHref refuses other sites and script schemes', () => {
    for (const href of [
        '//evil.com',
        '//evil.com/path',
        '/\\evil.com',
        '\\/evil.com',
        '\\\\evil.com',
        ' ///evil.com',
        'javascript:alert',
        'JaVaScRiPt:alert',
        'data:text/html,x',
        'vbscript:msgbox',
        'ftp://example.com',
        '',
    ]) {
        assert.equal(safeHref(href), false, href);
    }
});

test('renderMarkdown links only what safeHref allows', () => {
    const ok = renderMarkdown('[docs](https://example.com)');
    assert.match(ok, /<a href="https:\/\/example\.com" target="_blank" rel="noopener noreferrer">docs<\/a>/);

    const local = renderMarkdown('[record](/admin/r/companies/1)');
    assert.match(local, /<a href="\/admin\/r\/companies\/1"/);

    for (const src of ['[x](//evil.com)', '[x](/\\evil.com)', '[x](javascript:alert)']) {
        const html = renderMarkdown(src);
        assert.ok(!html.includes('<a '), `${src} -> ${html}`);
        assert.ok(html.includes('x'), src);
    }
});

test('renderMarkdown escapes the text it does not make into markup', () => {
    const html = renderMarkdown('<script>alert(1)</script>');
    assert.ok(!html.includes('<script>'));
    assert.ok(html.includes('&lt;script&gt;'));

    const link = renderMarkdown('[<img src=x onerror=alert(1)>](https://example.com)');
    assert.ok(!link.includes('<img'));
    assert.ok(link.includes('&lt;img'));
});

test('renderMarkdown takes no longer for a long run of brackets than for text', () => {
    // 128 KB took two minutes, on the page of whoever opened the record.
    for (const unit of ['[', '[a](', '**a', '`a', ' *a']) {
        const start = performance.now();
        renderMarkdown(unit.repeat((128 << 10) / unit.length));
        const took = performance.now() - start;
        assert.ok(took < 5000, `128 KB of ${unit} took ${took.toFixed(0)} ms`);
    }
    assert.match(renderMarkdown('[[1] docs](https://example.com)'), /docs/);
    assert.match(renderMarkdown('[wiki](https://example.com/a_(b)'), /<a href="https:\/\/example\.com\/a_\(b"/);
});
