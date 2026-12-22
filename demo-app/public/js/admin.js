// The directory's own admin components, loaded by Config.Scripts. Plain
// JavaScript with the panel's React (Admin.h), so no build step; colours
// come from the panel's CSS variables, so they follow the theme and brand.

const { h, register } = window.Admin;
const { useState } = window.Admin.React;

const css = (name) => `var(--color-${name})`;

// stepper: a number field with − and + buttons, for staff counts.
function Stepper({ id, field, value, onChange, onBlur, invalid, describedBy }) {
    const n = value === null || value === undefined || value === '' ? null : Number(value);
    const min = field.rules?.min ?? -Infinity;
    const max = field.rules?.max ?? Infinity;
    const set = (v) => onChange(v === null ? null : Math.min(max, Math.max(min, v)));
    const button = (label, text, delta) =>
        h('button', {
            type: 'button',
            'aria-label': label,
            onClick: () => set((n ?? 0) + delta),
            style: {
                width: 36, height: 36, border: `1px solid ${css('line-strong')}`, borderRadius: 6,
                background: css('surface'), color: css('ink'), fontSize: 18, lineHeight: 1, cursor: 'pointer',
            },
        }, text);
    return h('div', { style: { display: 'flex', gap: 6, alignItems: 'center' } },
        button('Decrease', '−', -1),
        h('input', {
            id, type: 'number', inputMode: 'numeric', value: n ?? '', onBlur,
            'aria-invalid': invalid || undefined, 'aria-describedby': describedBy,
            onChange: (e) => set(e.target.value === '' ? null : Number(e.target.value)),
            style: {
                width: 96, height: 36, textAlign: 'center', borderRadius: 6, background: css('surface'), color: css('ink'),
                border: `1px solid ${invalid ? css('danger') : css('line-strong')}`, fontVariantNumeric: 'tabular-nums',
            },
        }),
        button('Increase', '+', 1),
        ...[10, 50].map((step) => h('button', {
            key: step, type: 'button', onClick: () => set((n ?? 0) + step),
            style: { height: 28, padding: '0 8px', border: 'none', borderRadius: 6, background: css('surface-sunken'), color: css('ink-muted'), fontSize: 12, cursor: 'pointer' },
        }, `+${step}`)),
    );
}

// headcount: the staff count with a short bar, so big employers stand out
// in the list at a glance.
function Headcount({ value }) {
    if (value === null || value === undefined) return h('span', { style: { color: css('ink-faint') } }, '—');
    const share = Math.min(1, Math.log10(Number(value) + 1) / 3);
    return h('span', { style: { display: 'inline-flex', alignItems: 'center', gap: 8, justifyContent: 'flex-end' } },
        h('span', { 'aria-hidden': true, style: { width: 48, height: 6, borderRadius: 3, background: css('surface-sunken'), overflow: 'hidden' } },
            h('span', { style: { display: 'block', height: '100%', width: `${share * 100}%`, borderRadius: 3, background: css('accent') } })),
        h('span', { style: { fontVariantNumeric: 'tabular-nums', minWidth: 32, textAlign: 'right' } }, Number(value).toLocaleString(window.Admin.locale)),
    );
}

// publish-ring: what share of the directory is live, as a ring.
function PublishRing({ data }) {
    const [hover, setHover] = useState(false);
    const share = data.total ? data.live / data.total : 0;
    const r = 52;
    const length = 2 * Math.PI * r;
    return h('div', { style: { display: 'flex', alignItems: 'center', gap: 24 } },
        h('svg', { width: 128, height: 128, viewBox: '0 0 128 128', role: 'img', 'aria-label': `${data.words.live}: ${Math.round(share * 100)}%`,
            onMouseEnter: () => setHover(true), onMouseLeave: () => setHover(false) },
            h('circle', { cx: 64, cy: 64, r, fill: 'none', stroke: css('surface-sunken'), strokeWidth: 12 }),
            h('circle', { cx: 64, cy: 64, r, fill: 'none', stroke: css('accent'), strokeWidth: 12, strokeLinecap: 'round',
                strokeDasharray: `${length * share} ${length}`, transform: 'rotate(-90 64 64)' }),
            h('text', { x: 64, y: 70, textAnchor: 'middle', fontSize: 22, fontWeight: 600, fill: css('ink') },
                hover ? `${data.live}/${data.total}` : `${Math.round(share * 100)}%`)),
        h('dl', { style: { display: 'grid', gridTemplateColumns: 'auto auto', gap: '6px 16px', fontSize: 14, margin: 0 } },
            h('dt', { style: { color: css('ink-muted') } }, data.words.live), h('dd', { style: { margin: 0, fontWeight: 600 } }, data.live),
            h('dt', { style: { color: css('ink-muted') } }, data.words.drafts), h('dd', { style: { margin: 0, fontWeight: 600 } }, data.total - data.live),
            h('dt', { style: { color: css('ink-muted') } }, data.words.total), h('dd', { style: { margin: 0, fontWeight: 600 } }, data.total)),
    );
}

register('field', 'stepper', Stepper);
register('column', 'headcount', Headcount);
register('widget', 'publish-ring', PublishRing);
