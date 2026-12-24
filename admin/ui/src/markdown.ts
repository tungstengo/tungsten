// A small, safe Markdown renderer for previews: headings, paragraphs,
// lists, quotes, code, bold, italic and links. Every character of the input
// is HTML-escaped first, so stored text can never inject markup; links only
// keep http(s), mailto and relative targets.

const escape = (s: string) =>
    s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');

// safeHref keeps http(s), mailto, an anchor, and a path on this site. A
// path must start with one slash: "//host" and "/\host" are other sites to
// a browser, which reads a backslash as a slash.
export function safeHref(href: string): boolean {
    return /^(https?:|mailto:|#)/i.test(href) || /^\/(?![/\\])/.test(href);
}

function inline(s: string): string {
    const codes: string[] = [];
    let out = escape(s).replace(/`([^`]+)`/g, (_, c: string) => {
        codes.push(`<code>${c}</code>`);
        return `\u0000${codes.length - 1}\u0000`;
    });
    out = out
        .replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>')
        .replace(/(^|[^*])\*([^*\s][^*]*?)\*/g, '$1<em>$2</em>')
        // The lengths have an end, and a text no "[" of its own: without them
        // a long run of "[" kept the page busy for minutes.
        .replace(/\[([^[\]]{1,500})\]\(([^)\s]{1,2000})\)/g, (_, text: string, href: string) => (safeHref(href.replace(/&amp;/g, '&')) ? `<a href="${href}" target="_blank" rel="noopener noreferrer">${text}</a>` : text));
    // eslint-disable-next-line no-control-regex -- \u0000 marks where code spans go back
    return out.replace(/\u0000(\d+)\u0000/g, (_, i: string) => codes[Number(i)]);
}

export function renderMarkdown(src: string): string {
    const lines = src.replace(/\r\n?/g, '\n').split('\n');
    const html: string[] = [];
    let para: string[] = [];
    let list: { tag: 'ul' | 'ol'; items: string[] } | null = null;
    let code: string[] | null = null;

    const flushPara = () => {
        if (para.length) html.push(`<p>${inline(para.join(' '))}</p>`);
        para = [];
    };
    const flushList = () => {
        if (list) html.push(`<${list.tag}>${list.items.map((i) => `<li>${inline(i)}</li>`).join('')}</${list.tag}>`);
        list = null;
    };

    for (const line of lines) {
        if (code) {
            if (line.trim().startsWith('```')) {
                html.push(`<pre><code>${escape(code.join('\n'))}</code></pre>`);
                code = null;
            } else code.push(line);
            continue;
        }
        if (line.trim().startsWith('```')) {
            flushPara();
            flushList();
            code = [];
            continue;
        }
        const heading = line.match(/^(#{1,4})\s+(.*)$/);
        const bullet = line.match(/^\s*[-*+]\s+(.*)$/);
        const numbered = line.match(/^\s*\d+[.)]\s+(.*)$/);
        const quote = line.match(/^>\s?(.*)$/);
        if (heading) {
            flushPara();
            flushList();
            const level = heading[1].length + 1; // # is the page's h1, so start at h2
            html.push(`<h${level}>${inline(heading[2])}</h${level}>`);
        } else if (bullet || numbered) {
            flushPara();
            const tag = bullet ? 'ul' : 'ol';
            if (list && list.tag !== tag) flushList();
            list ??= { tag, items: [] };
            list.items.push((bullet ?? numbered)![1]);
        } else if (quote) {
            flushPara();
            flushList();
            html.push(`<blockquote>${inline(quote[1])}</blockquote>`);
        } else if (line.trim() === '') {
            flushPara();
            flushList();
        } else {
            flushList();
            para.push(line.trim());
        }
    }
    if (code) html.push(`<pre><code>${escape((code as string[]).join('\n'))}</code></pre>`);
    flushPara();
    flushList();
    return html.join('');
}
