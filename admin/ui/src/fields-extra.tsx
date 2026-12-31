// Richer inputs: radio cards, tags, Markdown, colour and slug. FieldInput
// in fields.tsx picks them by the field's type.

import { Bold, Heading2, Italic, Link2, List, Plus, Trash2, X } from 'lucide-react';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useId, useRef, useState } from 'react';

import { fetchTagSuggestions, type FieldSpec } from './api';
import { t } from './i18n';
import { slugify } from './letters';
import { tagsOf } from './lists';
import { renderMarkdown } from './markdown';
import { amountText, currencySymbol, toMinor } from './money';
import { numberText, typedNumber } from './numbers';

interface Props {
    field: FieldSpec;
    id: string;
    value: unknown;
    onChange: (value: unknown) => void;
    onBlur: () => void;
    invalid: boolean;
    describedBy?: string;
    inputClass: string;
    // path and slug find a Shared Tags field's suggestions.
    path?: string;
    slug?: string;
}

export interface Pair {
    key: string;
    value: string;
}

// pairsOf reads a KeyValue value: the stored JSON text, or the list itself.
export function pairsOf(value: unknown): Pair[] {
    let v = value;
    if (typeof v === 'string') {
        try {
            v = JSON.parse(v);
        } catch {
            return [];
        }
    }
    if (!Array.isArray(v)) return [];
    return v.filter((p) => p && typeof p === 'object').map((p) => ({ key: String(p.key ?? ''), value: String(p.value ?? '') }));
}

// KeyValueInput edits an ordered list of pairs: one row per pair, a button
// to add one. Empty rows are dropped by the server.
export function KeyValueInput({ field, id, value, onChange, onBlur, invalid, describedBy, inputClass }: Props) {
    const rows = pairsOf(value);
    const set = (i: number, patch: Partial<Pair>) => onChange(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));
    const cell = `${inputClass} h-8`;

    return (
        <div id={id} role="group" aria-describedby={describedBy} aria-invalid={invalid || undefined} className="flex flex-col gap-1.5">
            {rows.length > 0 && (
                <div className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)_2rem] gap-1.5 text-xs text-ink-muted">
                    <span>{field.key_label ?? t.key}</span>
                    <span>{field.value_label ?? t.value}</span>
                </div>
            )}
            {rows.map((r, i) => (
                <div key={i} className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)_2rem] gap-1.5">
                    <input aria-label={`${field.key_label ?? t.key} ${i + 1}`} value={r.key} onChange={(e) => set(i, { key: e.target.value })} onBlur={onBlur} className={cell} />
                    <input aria-label={`${field.value_label ?? t.value} ${i + 1}`} value={r.value} onChange={(e) => set(i, { value: e.target.value })} onBlur={onBlur} className={cell} />
                    <button
                        type="button"
                        aria-label={t.removeRow(i + 1)}
                        onClick={() => onChange(rows.filter((_, j) => j !== i))}
                        className="grid size-8 place-items-center rounded-md text-ink-faint hover:bg-surface-sunken hover:text-danger"
                    >
                        <Trash2 className="size-4" />
                    </button>
                </div>
            ))}
            <button
                type="button"
                onClick={() => onChange([...rows, { key: '', value: '' }])}
                className="inline-flex h-8 w-fit items-center gap-1.5 rounded-md border border-dashed border-line-strong px-2.5 text-sm text-ink-muted hover:border-ink-faint hover:text-ink"
            >
                <Plus className="size-4" />
                {t.addRow}
            </button>
        </div>
    );
}

export function RadioCards({ field, id, value, onChange, describedBy }: Props) {
    const current = value === null || value === undefined ? '' : String(value);
    return (
        <div id={id} role="radiogroup" aria-describedby={describedBy} className="flex flex-wrap gap-2">
            {field.options?.map((o) => {
                const v = String(o.value);
                const on = v === current;
                return (
                    <label
                        key={v}
                        className={`inline-flex h-9 cursor-pointer items-center gap-2 rounded-md border px-3 text-sm transition-colors has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-accent/70 ${
                            on ? 'border-accent bg-accent/10 font-medium text-ink' : 'border-line-strong text-ink-muted hover:bg-surface-sunken hover:text-ink'
                        }`}
                    >
                        <input type="radio" name={field.name} value={v} checked={on} onChange={() => onChange(v)} className="sr-only" />
                        <span className={`grid size-3.5 place-items-center rounded-full border ${on ? 'border-accent' : 'border-line-strong'}`}>
                            {on && <span className="size-1.5 rounded-full bg-accent" />}
                        </span>
                        {o.label}
                    </label>
                );
            })}
            {!field.rules.required && current !== '' && (
                <button
                    type="button"
                    onClick={() => onChange(null)}
                    aria-label={t.clearChoice(field.label)}
                    className="inline-flex h-9 items-center gap-1 rounded-md px-2 text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/70"
                >
                    <X className="size-3.5" aria-hidden />
                    {t.clear}
                </button>
            )}
        </div>
    );
}

// NumberInput edits a number as the user's language writes it, "1250,5"; the
// form keeps it as the server reads it, "1250.5".
export function NumberInput({ field, id, value, onChange, onBlur, invalid, describedBy, inputClass }: Props) {
    const [text, setText] = useState(() => numberText(value));
    // A value set from outside (a reset, a default) replaces the draft.
    useEffect(() => {
        if (typedNumber(text) !== String(value ?? '')) setText(numberText(value));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a value from outside replaces the draft, not the user's own typing
    }, [value]);
    return (
        <input
            id={id}
            name={field.name}
            type="text"
            inputMode="decimal"
            value={text}
            placeholder={field.placeholder}
            aria-invalid={invalid || undefined}
            aria-describedby={describedBy}
            onChange={(e) => {
                setText(e.target.value);
                onChange(typedNumber(e.target.value));
            }}
            onBlur={() => {
                // What was understood is shown: "25.000" becomes 25000.
                setText(numberText(typedNumber(text)));
                onBlur();
            }}
            className={inputClass}
        />
    );
}

// MoneyInput edits an amount; the form keeps minor units (cents), which is
// what the server stores. Text it cannot read goes to the server as typed,
// so the error comes from the same rules as everywhere else.
export function MoneyInput({ field, id, value, onChange, onBlur, invalid, describedBy, inputClass }: Props) {
    const currency = field.currency ?? 'USD';
    const [text, setText] = useState(() => (typeof value === 'string' ? value : amountText(value, currency)));
    // A value set from outside (a reset, a default) replaces the draft.
    useEffect(() => {
        if (typeof value !== 'string' && toMinor(text, currency) !== (value ?? null)) setText(amountText(value, currency));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a value from outside replaces the draft, not the user's own typing
    }, [value, currency]);
    return (
        <div className="relative">
            <span className="pointer-events-none absolute top-1/2 start-3 -translate-y-1/2 text-sm text-ink-faint" aria-hidden>
                {currencySymbol(currency)}
            </span>
            <input
                id={id}
                name={field.name}
                type="text"
                inputMode="decimal"
                autoComplete="off"
                value={text}
                placeholder={field.placeholder ?? amountText(0, currency)}
                aria-invalid={invalid || undefined}
                aria-describedby={describedBy}
                onChange={(e) => {
                    setText(e.target.value);
                    onChange(toMinor(e.target.value, currency));
                }}
                onBlur={() => {
                    const minor = toMinor(text, currency);
                    if (typeof minor === 'number') setText(amountText(minor, currency));
                    onBlur();
                }}
                className={`${inputClass} ps-8 text-end tabular-nums`}
            />
        </div>
    );
}

// CheckboxListInput picks any number of the field's options.
export function CheckboxListInput({ field, id, value, onChange, describedBy }: Props) {
    const picked = tagsOf(value);
    const toggle = (v: string) => {
        const next = picked.includes(v) ? picked.filter((p) => p !== v) : [...picked, v];
        onChange(next.length ? next : null);
    };
    const options = field.options ?? [];
    // One that is no longer offered keeps its box while it is held. The server
    // refuses a changed list with it in, so it must be there to be unticked.
    const retired = picked.filter((p) => !options.some((o) => String(o.value) === p)).map((p) => ({ value: p, label: p }));
    return (
        <div id={id} role="group" aria-describedby={describedBy} className="grid gap-x-4 gap-y-1.5 sm:grid-cols-2">
            {[...options, ...retired].map((o) => {
                const v = String(o.value);
                return (
                    <label key={v} className="inline-flex cursor-pointer items-center gap-2 py-1 text-sm text-ink">
                        <input
                            type="checkbox"
                            name={field.name}
                            value={v}
                            checked={picked.includes(v)}
                            onChange={() => toggle(v)}
                            className="size-4 rounded border-line-strong accent-[var(--color-accent)]"
                        />
                        {o.label}
                    </label>
                );
            })}
        </div>
    );
}

export function TagsInput({ field, id, value, onChange, onBlur, invalid, describedBy, path, slug }: Props) {
    const tags = tagsOf(value);
    const [draft, setDraft] = useState('');
    const input = useRef<HTMLInputElement>(null);
    const listId = useId();
    // A Shared field suggests the pool's tags in use, as the user types.
    const suggestions = useTagSuggestions(!!field.shared && !!path && !!slug, path ?? '', slug ?? '', field.name, draft);
    const offered = suggestions.filter((s) => !tags.some((x) => x.toLowerCase() === s.toLowerCase()));

    const add = (raw: string) => {
        const next = raw.split(',').map((s) => s.trim()).filter((s) => s && !tags.includes(s));
        if (next.length) onChange([...tags, ...next]);
        setDraft('');
    };

    return (
        <div
            onClick={() => input.current?.focus()}
            className={`adm-input flex min-h-9 w-full cursor-text flex-wrap items-center gap-1.5 rounded-md border bg-surface px-1.5 py-1 focus-within:ring-2 ${
                invalid ? 'border-danger focus-within:ring-danger/60' : 'border-line-strong focus-within:border-accent focus-within:ring-accent/70'
            }`}
        >
            {tags.map((tag) => (
                <span key={tag} className="inline-flex h-6 items-center gap-1 rounded bg-surface-sunken pe-1 ps-2 text-[13px]">
                    {tag}
                    <button
                        type="button"
                        aria-label={t.removeTag(tag)}
                        onClick={(e) => {
                            e.stopPropagation();
                            onChange(tags.filter((x) => x !== tag));
                        }}
                        className="grid size-4 place-items-center rounded text-ink-faint hover:bg-line hover:text-ink"
                    >
                        <X className="size-3" />
                    </button>
                </span>
            ))}
            <input
                ref={input}
                id={id}
                name={field.name}
                value={draft}
                aria-invalid={invalid || undefined}
                aria-describedby={describedBy}
                placeholder={tags.length ? '' : field.placeholder ?? t.addTag}
                list={offered.length ? listId : undefined}
                autoComplete="off"
                onChange={(e) => (e.target.value.includes(',') ? add(e.target.value) : setDraft(e.target.value))}
                onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                        e.preventDefault();
                        add(draft);
                    } else if (e.key === 'Backspace' && draft === '' && tags.length) {
                        onChange(tags.slice(0, -1));
                    }
                }}
                onBlur={() => {
                    if (draft.trim()) add(draft);
                    onBlur();
                }}
                className="h-7 min-w-32 flex-1 bg-transparent px-1.5 text-sm placeholder:text-ink-faint focus:outline-none"
            />
            {offered.length > 0 && (
                <datalist id={listId}>
                    {offered.map((s) => <option key={s} value={s} />)}
                </datalist>
            )}
        </div>
    );
}

// useTagSuggestions fetches a tag pool's suggestions for what is typed,
// kept for a minute per term.
export function useTagSuggestions(enabled: boolean, path: string, slug: string, name: string, q: string): string[] {
    const term = q.trim();
    const res = useQuery({
        queryKey: ['tags', slug, name, term],
        queryFn: () => fetchTagSuggestions(path, slug, name, term),
        enabled,
        staleTime: 60_000,
        placeholderData: (prev) => prev,
    });
    return res.data?.data.map((s) => s.name) ?? [];
}

export function MarkdownInput({ field, id, value, onChange, onBlur, invalid, describedBy }: Props) {
    const text = value === null || value === undefined ? '' : String(value);
    const [tab, setTab] = useState<'write' | 'preview'>('write');
    const area = useRef<HTMLTextAreaElement>(null);

    // wrap puts before/after around the selection, or inserts a sample.
    const wrap = (before: string, after: string, sample: string, linePrefix = false) => {
        const el = area.current;
        if (!el) return;
        const { selectionStart: s, selectionEnd: e } = el;
        const picked = text.slice(s, e) || sample;
        const start = linePrefix ? text.lastIndexOf('\n', s - 1) + 1 : s;
        const next = linePrefix
            ? text.slice(0, start) + before + text.slice(start)
            : text.slice(0, s) + before + picked + after + text.slice(e);
        onChange(next);
        requestAnimationFrame(() => {
            el.focus();
            const at = linePrefix ? s + before.length : s + before.length;
            el.setSelectionRange(at, linePrefix ? e + before.length : at + picked.length);
        });
    };

    const tool = (label: string, Icon: typeof Bold, run: () => void) => (
        <button type="button" title={label} aria-label={label} onClick={run} disabled={tab === 'preview'} className="grid size-7 place-items-center rounded text-ink-muted hover:bg-surface-sunken hover:text-ink disabled:opacity-40">
            <Icon className="size-4" />
        </button>
    );

    return (
        <div className={`overflow-hidden rounded-md border bg-surface ${invalid ? 'border-danger' : 'border-line-strong focus-within:border-accent focus-within:ring-2 focus-within:ring-accent/70'}`}>
            <div className="flex items-center justify-between border-b border-line px-1.5 py-1">
                <div role="tablist" className="flex gap-0.5">
                    {(['write', 'preview'] as const).map((k) => (
                        <button
                            key={k}
                            type="button"
                            role="tab"
                            aria-selected={tab === k}
                            onClick={() => setTab(k)}
                            className={`h-7 rounded px-2.5 text-[13px] ${tab === k ? 'bg-surface-sunken font-medium text-ink' : 'text-ink-muted hover:text-ink'}`}
                        >
                            {k === 'write' ? t.write : t.preview}
                        </button>
                    ))}
                </div>
                <div className="flex gap-0.5">
                    {tool(t.heading, Heading2, () => wrap('## ', '', '', true))}
                    {tool(t.bold, Bold, () => wrap('**', '**', t.bold))}
                    {tool(t.italic, Italic, () => wrap('*', '*', t.italic))}
                    {tool(t.link, Link2, () => wrap('[', '](https://)', t.link))}
                    {tool(t.list, List, () => wrap('- ', '', '', true))}
                </div>
            </div>
            {tab === 'write' ? (
                <textarea
                    ref={area}
                    id={id}
                    name={field.name}
                    rows={8}
                    value={text}
                    placeholder={field.placeholder}
                    aria-invalid={invalid || undefined}
                    aria-describedby={describedBy}
                    onChange={(e) => onChange(e.target.value)}
                    onBlur={onBlur}
                    className="block w-full resize-y bg-transparent px-3 py-2.5 font-mono text-[13px] leading-relaxed placeholder:text-ink-faint focus:outline-none"
                />
            ) : text.trim() ? (
                <div className="prose-admin min-h-[11.5rem] px-3 py-2.5 text-sm" dangerouslySetInnerHTML={{ __html: renderMarkdown(text) }} />
            ) : (
                <p className="min-h-[11.5rem] px-3 py-2.5 text-sm text-ink-faint">{t.nothingToPreview}</p>
            )}
        </div>
    );
}

export function ColorInput({ field, id, value, onChange, onBlur, invalid, describedBy, inputClass }: Props) {
    const text = value === null || value === undefined ? '' : String(value);
    const valid = /^#[0-9a-fA-F]{6}$/.test(text);
    return (
        <div className="flex items-center gap-2">
            <label className="relative size-9 shrink-0 cursor-pointer overflow-hidden rounded-md border border-line-strong" style={{ background: valid ? text : undefined }}>
                {!valid && <span className="absolute inset-0 bg-[repeating-conic-gradient(var(--color-line)_0_25%,transparent_0_50%)] bg-[length:10px_10px]" />}
                <input type="color" tabIndex={-1} aria-hidden="true" value={valid ? text.toLowerCase() : '#000000'} onChange={(e) => onChange(e.target.value)} className="absolute inset-0 cursor-pointer opacity-0" />
            </label>
            <input
                id={id}
                name={field.name}
                value={text}
                placeholder={field.placeholder ?? '#2563eb'}
                maxLength={7}
                spellCheck={false}
                aria-invalid={invalid || undefined}
                aria-describedby={describedBy}
                onChange={(e) => onChange(e.target.value)}
                onBlur={onBlur}
                className={`${inputClass} w-36 font-mono uppercase`}
            />
        </div>
    );
}

export function SlugInput({ field, id, value, onChange, onBlur, invalid, describedBy }: Props) {
    const text = value === null || value === undefined ? '' : String(value);
    return (
        <div className={`flex items-center rounded-md border bg-surface focus-within:ring-2 ${invalid ? 'border-danger focus-within:ring-danger/60' : 'border-line-strong focus-within:border-accent focus-within:ring-accent/70'}`}>
            <span className="ps-3 font-mono text-[13px] text-ink-faint select-none">/</span>
            <input
                id={id}
                name={field.name}
                value={text}
                spellCheck={false}
                aria-invalid={invalid || undefined}
                aria-describedby={describedBy}
                // Light cleanup while typing, so a trailing dash survives; full slugify on blur.
                onChange={(e) => onChange(e.target.value.toLowerCase().replace(/\s+/g, '-'))}
                onBlur={() => {
                    onChange(slugify(text));
                    onBlur();
                }}
                className="h-9 w-full bg-transparent pe-3 ps-0.5 font-mono text-[13px] focus:outline-none"
            />
        </div>
    );
}
