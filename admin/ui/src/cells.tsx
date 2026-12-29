// Renders one table cell by column type. Adding a column type means adding a
// Go builder in admin/column and a case here.

import { createContext, useContext } from 'react';
import { Check, ImageIcon, Minus } from 'lucide-react';

import type { ColumnSpec, FieldSpec } from './api';
import { pairsOf } from './fields-extra';
import { tagsOf } from './lists';
import { filesOf, plainText } from './fields-rich';
import { repeaterItems } from './fields-repeater';
import { locale, t } from './i18n';
import { renderMarkdown } from './markdown';
import { since } from './since';
import { formatMoney } from './money';
import { formatNumber } from './numbers';
import { isTranslations, pick, useContentLocale } from './contentLocale';
import { fileSize, mediaOf, type MediaValue } from './fields-media';
import { useLightbox } from './Lightbox';
import { Boundary, useExtension } from './extensions';

const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
const dateFormat = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' });
const dateTimeFormat = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' });
const utcDateFormat = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' });

// isDateOnly: a date without a time (a DATE column) arrives as midnight UTC
// or as "2026-12-06"; it is that day for every viewer, not the evening
// before west of Greenwich.
const isDateOnly = (v: string) => /^\d{4}-\d{2}-\d{2}(?:T00:00:00(?:\.0+)?(?:Z|\+00:00))?$/.test(v);

// names is the column's id → label map, for BelongsToMany chips.
// sub is a Repeater column's sub-fields, from the form, for the detail page.
// linked turns a BelongsTo's name into a link to its record; a cell that is
// itself in a link or a button leaves it out.
type CellProps = { column: ColumnSpec; value: unknown; label?: string; names?: Record<string, string>; full?: boolean; sub?: FieldSpec[]; linked?: boolean; wrap?: boolean };

// RecordLinks says where a record of a resource is: nowhere for one this
// user may not open. The app provides it.
export const RecordLinks = createContext<{ to: (slug: string, id: string) => string | undefined; go: (href: string) => void }>({ to: () => undefined, go: () => {} });

// Cell draws the app's component for a column that names one, and the
// built-in cell otherwise or when that component fails.
export function Cell(props: CellProps) {
    const lang = useContentLocale();
    if (isTranslations(props.value) && props.column.type !== 'key_value' && props.column.type !== 'media') {
        props = { ...props, value: pick(props.value, lang.current, lang.fallback) || null };
    }
    const Custom = useExtension<{ column: ColumnSpec; value: unknown; full: boolean }>('column', props.column.component);
    if (!Custom) return <BuiltinCell {...props} />;
    return (
        <Boundary name={props.column.component!} fallback={<BuiltinCell {...props} />}>
            <Custom column={props.column} value={props.value} full={!!props.full} />
        </Boundary>
    );
}

function BuiltinCell({ column, value, label, names, full, sub, linked, wrap }: CellProps) {
    // A gallery column holds a JSON list of paths: the first, then a count.
    if (column.type === 'image' && typeof value === 'string' && value.startsWith('[')) {
        const files = filesOf(value).filter((p) => names?.[p]);
        if (full && files.length > 0) {
            return <PictureList urls={files.map((p) => names![p])} />;
        }
        if (files.length > 0) {
            return (
                <span className="relative block size-8 shrink-0">
                    <img src={names![files[0]]} alt="" loading="lazy" width={32} height={32} className="block size-8 max-w-none rounded-md border border-line object-cover" />
                    {files.length > 1 && <span className="absolute -end-1.5 -bottom-1.5 rounded-full border border-surface bg-ink px-1 text-[10px] leading-4 font-medium text-canvas tabular-nums">+{files.length - 1}</span>}
                </span>
            );
        }
        label = undefined;
    }
    // A missing image keeps its square, so the names beside it stay aligned,
    // and shows an icon: an empty box looks like a picture that failed to load.
    if (column.type === 'image' && (!value || !label)) {
        if (full) return <span className="text-ink-faint">—</span>;
        return (
            <span aria-hidden="true" className="grid size-8 shrink-0 place-items-center rounded-md bg-surface-sunken text-ink-faint ring-1 ring-line ring-inset">
                <ImageIcon className="size-4 opacity-60" strokeWidth={1.5} />
            </span>
        );
    }
    if (value === null || value === undefined || value === '') {
        return <span className="text-ink-faint">—</span>;
    }

    if (column.type === 'belongs_to_many') {
        const ids = Array.isArray(value) ? value.map(String) : [];
        if (ids.length === 0) return <span className="text-ink-faint">—</span>;
        const shown = full ? ids : ids.slice(0, 2);
        const all = ids.map((id) => names?.[id] ?? `#${id}`).join(', ');
        return (
            <span className={`flex gap-1 ${full ? 'flex-wrap' : 'whitespace-nowrap'}`} title={full ? undefined : all}>
                {shown.map((id) => <span key={id} className="rounded bg-surface-sunken px-1.5 py-0.5 text-xs text-ink-muted">{names?.[id] ?? `#${id}`}</span>)}
                {ids.length > shown.length && <span className="px-0.5 py-0.5 text-xs text-ink-faint">+{ids.length - shown.length}</span>}
            </span>
        );
    }

    if (column.type === 'media') {
        const items = mediaOf(value);
        if (items.length === 0) return <span className="text-ink-faint">—</span>;
        if (!full) {
            const first = items[0];
            return (
                <span className="inline-flex items-center gap-1.5">
                    {first.thumb ? (
                        <img src={first.thumb} alt={first.alt ?? ''} loading="lazy" width={32} height={32} className="block size-8 max-w-none shrink-0 rounded-md border border-line object-cover" />
                    ) : (
                        <span className="max-w-40 truncate text-ink-muted">{first.name}</span>
                    )}
                    {items.length > 1 && <span className="text-xs text-ink-faint tabular-nums">+{items.length - 1}</span>}
                </span>
            );
        }
        return <MediaList items={items} />;
    }

    if (column.type === 'rich_text') {
        // The server cleans rich text before it reaches the page.
        if (full) return <div className="prose-admin" dangerouslySetInnerHTML={{ __html: String(value) }} />;
        const text = plainText(String(value));
        return <span className="block max-w-80 truncate text-ink-muted">{text}</span>;
    }
    if (column.type === 'key_value') {
        const pairs = pairsOf(value);
        if (pairs.length === 0) return <span className="text-ink-faint">—</span>;
        if (full) {
            return (
                <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
                    {pairs.map((p) => (
                        <div key={p.key} className="contents">
                            <dt className="text-ink-muted">{p.key}</dt>
                            <dd>{p.value ? <bdi>{p.value}</bdi> : <span className="text-ink-faint">—</span>}</dd>
                        </div>
                    ))}
                </dl>
            );
        }
        return (
            <span className="whitespace-nowrap" title={pairs.map((p) => `${p.key}: ${p.value}`).join('\n')}>
                <span className="text-ink-muted">{pairs[0].key}:</span> <bdi>{pairs[0].value}</bdi>
                {pairs.length > 1 && <span className="ms-1 text-xs text-ink-faint">+{pairs.length - 1}</span>}
            </span>
        );
    }

    if (column.type === 'repeater') {
        const items = repeaterItems(value);
        if (items.length === 0) return <span className="text-ink-faint">—</span>;
        if (!full || !sub) return <span className="text-ink-muted tabular-nums">{t.itemCount(items.length)}</span>;
        const cols = sub.filter((f) => f.type !== 'section' && f.type !== 'hidden');
        return (
            <div className="overflow-x-auto rounded-lg border border-line">
                <table className="adm-table w-full text-sm">
                    <thead>
                        <tr className="border-b border-line bg-surface-sunken/60 text-start text-xs text-ink-muted">
                            {cols.map((f) => <th key={f.name} className="px-3 py-2 text-start font-medium">{f.label}</th>)}
                        </tr>
                    </thead>
                    <tbody>
                        {items.map((item, i) => (
                            <tr key={i} className="border-b border-line last:border-0">
                                {cols.map((f) => (
                                    <td key={f.name} className="px-3 py-2">{subText(f, item[f.name])}</td>
                                ))}
                            </tr>
                        ))}
                    </tbody>
                </table>
            </div>
        );
    }

    switch (column.type) {
        case 'relation':
            if (label === undefined) return <bdi className="text-ink-faint">#{String(value)}</bdi>;
            return linked ? <RecordLink slug={column.resource} id={String(value)} label={label} full={full} /> : <Line text={label} full={full} />;
        case 'image':
            return label ? (
                <img src={label} alt="" loading="lazy" width={32} height={32} className="block size-8 max-w-none shrink-0 rounded-md border border-line object-cover" />
            ) : (
                <span className="text-ink-faint">—</span>
            );
        case 'money':
            return <bdi className="tabular-nums">{formatMoney(value, column.currency, column.whole)}</bdi>;
        case 'number':
            return <bdi className="tabular-nums">{formatNumber(value)}</bdi>;
        case 'boolean':
        case 'toggle':
            // The detail page spells it out; a table column of ticks reads at a glance.
            if (full) {
                return value ? (
                    <span className="inline-flex items-center gap-1.5"><Check className="size-4 text-positive" aria-hidden />{t.yes}</span>
                ) : (
                    <span className="inline-flex items-center gap-1.5 text-ink-muted"><Minus className="size-4 text-ink-faint" aria-hidden />{t.no}</span>
                );
            }
            return value ? (
                <Check className="size-4 text-positive" aria-label={t.yes} />
            ) : (
                <Minus className="size-4 text-ink-faint" aria-label={t.no} />
            );
        case 'badge':
            return <Badge value={value} map={column.map} tones={column.tones} />;
        case 'tags':
            return (
                <span className="flex flex-wrap gap-1">
                    {tagsOf(value).map((tag) => <span key={tag} className="rounded bg-surface-sunken px-1.5 py-0.5 text-xs text-ink-muted">{column.map?.[tag] ?? tag}</span>)}
                </span>
            );
        case 'color':
            return (
                <span className="inline-flex items-center gap-2 font-mono text-[13px] uppercase">
                    <span className="size-4 rounded border border-line" style={{ background: String(value) }} />
                    {String(value)}
                </span>
            );
        case 'markdown':
            return full ? (
                <div className="prose-admin" dangerouslySetInnerHTML={{ __html: renderMarkdown(String(value)) }} />
            ) : (
                <span className="line-clamp-1 max-w-80 text-ink-muted">{String(value).replace(/[#*`>_[\]]/g, '').split('\n').find((l) => l.trim())}</span>
            );
        case 'date':
            return <DateCell value={String(value)} since={column.since} />;
        default:
            // Isolated, a value keeps its own direction among the page's:
            // a phone number (+43 1 555) or a time range reads left to right
            // in an Arabic panel, an Arabic name right to left in an English one.
            return <Line text={String(value)} full={full} wrap={wrap} />;
    }
}

// Line is a text on one line of a list, cut where it would push the other
// columns out; the whole of it is in the tooltip and on the record's page.
// The rows of a page's table have no page of their own: there it wraps.
function Line({ text, full, wrap }: { text: string; full?: boolean; wrap?: boolean }) {
    if (full) return <bdi>{text}</bdi>;
    if (wrap) return <bdi className="line-clamp-6 w-max max-w-96 wrap-anywhere whitespace-normal" title={text.length > 150 ? text : undefined}>{text}</bdi>;
    return <bdi className="block max-w-96 truncate" title={text.length > 40 ? text : undefined}>{text}</bdi>;
}

function RecordLink({ slug, id, label, full }: { slug?: string; id: string; label: string; full?: boolean }) {
    const links = useContext(RecordLinks);
    const href = slug ? links.to(slug, id) : undefined;
    if (!href) return <Line text={label} full={full} />;
    return (
        <a
            href={href}
            onClick={(e) => {
                e.stopPropagation(); // the row opens its own record
                if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
                e.preventDefault();
                links.go(href);
            }}
            className="underline decoration-line-strong hover:decoration-current"
        >
            <Line text={label} full={full} />
        </a>
    );
}

function Badge({ value, map, tones: named }: { value: unknown; map?: Record<string, string>; tones?: ColumnSpec['tones'] }) {
    const key = String(value);
    const label = map?.[key] ?? key;
    const tone = named?.[key] ?? (value === true || key === 'true' ? 'positive' : value === false || key === 'false' ? 'neutral' : toneFor(key));

    const tones: Record<string, string> = {
        positive: 'bg-positive-soft text-positive',
        neutral: 'bg-surface-sunken text-ink-muted',
        accent: 'bg-accent-soft text-accent',
        warning: 'bg-warning-soft text-warning',
        danger: 'bg-danger-soft text-danger',
    };

    return (
        <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium ${tones[tone]}`}>{label}</span>
    );
}

// toneFor gives other values a stable colour, so the same value always looks the same.
function toneFor(key: string): 'accent' | 'warning' | 'neutral' {
    let h = 0;
    for (const ch of key) h = (h * 31 + ch.charCodeAt(0)) | 0;
    return (['accent', 'warning', 'neutral'] as const)[Math.abs(h) % 3];
}

function DateCell({ value, since }: { value: string; since?: boolean }) {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) {
        return <span>{value}</span>;
    }

    if (isDateOnly(value)) {
        const day = utcDateFormat.format(date);
        return (
            <time dateTime={value.slice(0, 10)} title={day} className="tabular-nums">
                {since ? sinceText(date) : day}
            </time>
        );
    }
    const full = dateTimeFormat.format(date);
    return (
        <time dateTime={date.toISOString()} title={full} className="tabular-nums">
            {since ? sinceText(date) : dateFormat.format(date)}
        </time>
    );
}

const sinceText = (date: Date) => since(date, Date.now(), relative);

// subText shows one Repeater sub-value: an option's label, yes/no, a day, a
// time on the user's clock, or the text.
function subText(f: FieldSpec, v: unknown): React.ReactNode {
    if (v === null || v === undefined || v === '') return <span className="text-ink-faint">—</span>;
    if (f.type === 'toggle') return v ? t.yes : t.no;
    if (f.type === 'date' || f.type === 'datetime') {
        const date = new Date(String(v));
        if (!Number.isNaN(date.getTime())) return (f.type === 'date' ? utcDateFormat : dateTimeFormat).format(date);
    }
    const option = f.options?.find((o) => String(o.value) === String(v));
    return option ? option.label : String(v);
}

// PictureList is a gallery column's pictures on a record page; a click
// opens them large over the page.
function PictureList({ urls }: { urls: string[] }) {
    const { open, lightbox } = useLightbox(urls.map((src) => ({ src, alt: '' })));
    return (
        <span className="flex flex-wrap gap-2">
            {urls.map((src, i) => (
                <a
                    key={src}
                    href={src}
                    onClick={(e) => {
                        e.preventDefault();
                        open(i);
                    }}
                    className="cursor-zoom-in"
                >
                    <img src={src} alt="" loading="lazy" className="size-24 rounded-md border border-line object-cover" />
                </a>
            ))}
            {lightbox}
        </span>
    );
}

// MediaList is a Media column's files on a record page. Pictures open large
// over the page, the arrows stepping through them; other files open as the
// browser opens them.
function MediaList({ items }: { items: MediaValue[] }) {
    const pictures = items.filter((m) => m.thumb && m.url);
    const { open, lightbox } = useLightbox(pictures.map((m) => ({ src: m.url!, alt: m.alt ?? '', caption: m.alt || m.name })));
    return (
        <>
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(8rem,1fr))] gap-2">
                {items.map((m) => (
                    <li key={m.id}>
                        <a
                            href={m.url}
                            target="_blank"
                            rel="noopener noreferrer"
                            onClick={(e) => {
                                const i = pictures.indexOf(m);
                                if (i >= 0) {
                                    e.preventDefault();
                                    open(i);
                                }
                            }}
                            className={`group block overflow-hidden rounded-md border border-line bg-surface-sunken ${m.thumb ? 'cursor-zoom-in' : ''}`}
                        >
                            {m.thumb ? (
                                <img src={m.thumb} alt={m.alt ?? ''} loading="lazy" className="aspect-[4/3] w-full object-cover transition-opacity group-hover:opacity-90" />
                            ) : (
                                <span className="flex aspect-[4/3] items-center justify-center p-2 text-center text-xs break-all text-ink-muted">{m.name}</span>
                            )}
                        </a>
                        <span className="mt-1 block truncate text-xs text-ink-muted" title={m.alt || m.name}>
                            {m.alt || m.name}
                            {m.size ? ` · ${fileSize(m.size)}` : ''}
                        </span>
                    </li>
                ))}
            </ul>
            {lightbox}
        </>
    );
}
