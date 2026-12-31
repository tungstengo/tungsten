// The filter bar: one chip per filter. A chip opens a small popover to pick
// a value; an active chip shows the value and a button to clear it. Values
// live in the URL as filter[name] (and filter[name][from|to] for dates).

import { useQuery } from '@tanstack/react-query';
import { Check, ChevronDown, LoaderCircle, Search, X } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';

import { fetchOptions, type FilterSpec } from './api';
import { useTagSuggestions } from './fields-extra';
import { locale, t } from './i18n';
import { amountParam, amountText, currencySymbol, formatMoney, toMinor } from './money';
import { formatNumber, isNumber, numberText, typedNumber } from './numbers';
import { Option, useActive } from './options';

export type FilterValues = Record<string, string>;

interface Props {
    filters: FilterSpec[];
    values: FilterValues;
    labels: Record<string, string>;
    onChange: (next: FilterValues) => void;
    path: string;
    slug: string;
}

export function FilterBar({ filters, values, labels, onChange, path, slug }: Props) {
    if (filters.length === 0) return null;
    const active = Object.keys(values).length > 0;

    const set = (patch: FilterValues, remove: string[] = []) => {
        const next = { ...values, ...patch };
        for (const k of remove) delete next[k];
        for (const [k, v] of Object.entries(next)) if (v === '') delete next[k];
        onChange(next);
    };

    return (
        <div className="relative flex flex-wrap items-center gap-2 max-sm:flex-nowrap max-sm:overflow-x-auto max-sm:[scrollbar-width:none]">
            {filters.map((f) => (
                <FilterChip key={f.name} filter={f} values={values} label={labels[f.name]} set={set} path={path} slug={slug} />
            ))}
            {active && (
                <button type="button" onClick={() => onChange({})} className="h-8 rounded-md px-2 text-sm text-ink-muted hover:text-ink">
                    {t.clearFilters}
                </button>
            )}
        </div>
    );
}

interface ChipProps {
    filter: FilterSpec;
    values: FilterValues;
    label?: string;
    set: (patch: FilterValues, remove?: string[]) => void;
    path: string;
    slug: string;
}

function FilterChip({ filter, values, label, set, path, slug }: ChipProps) {
    const [open, setOpen] = useState(false);
    const root = useRef<HTMLDivElement>(null);
    const chip = useRef<HTMLButtonElement>(null);
    const popId = useId();
    const keys = filter.type === 'date_range' ? [`${filter.name}.from`, `${filter.name}.to`]
        : filter.type === 'number_range' ? [`${filter.name}.min`, `${filter.name}.max`] : [filter.name];
    const summary = summarize(filter, values, label);

    // Picking and Escape give the focus back to the chip it was opened from.
    const close = () => {
        setOpen(false);
        chip.current?.focus();
    };

    useEffect(() => {
        if (!open) return;
        const onDown = (e: MouseEvent) => !root.current?.contains(e.target as Node) && setOpen(false);
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close();
        document.addEventListener('mousedown', onDown);
        document.addEventListener('keydown', onKey);
        return () => {
            document.removeEventListener('mousedown', onDown);
            document.removeEventListener('keydown', onKey);
        };
    }, [open]);

    return (
        <div ref={root} className="relative shrink-0">
            <div
                className={`flex h-8 items-center rounded-full border text-sm transition-colors ${
                    summary ? 'border-accent/40 bg-accent-soft text-accent' : 'border-dashed border-line-strong bg-surface text-ink-muted hover:text-ink'
                }`}
            >
                <button
                    ref={chip}
                    type="button"
                    aria-expanded={open}
                    aria-controls={popId}
                    onClick={() => setOpen(!open)}
                    className="flex h-full items-center gap-1.5 pe-2 ps-3"
                >
                    <span className={summary ? 'font-medium' : ''}>
                        {filter.label}
                        {summary ? ':' : ''}
                    </span>
                    {summary && <span className="max-w-40 truncate">{summary}</span>}
                    {!summary && <ChevronDown className="size-3.5" />}
                </button>
                {summary && (
                    <button
                        type="button"
                        aria-label={t.clearFilter(filter.label)}
                        onClick={() => set({}, keys)}
                        className="me-1 grid size-6 place-items-center rounded-full hover:bg-accent/15"
                    >
                        <X className="size-3.5" />
                    </button>
                )}
            </div>

            {open && (
                <div id={popId} className="absolute top-full start-0 z-20 mt-1.5 min-w-56 overflow-hidden rounded-lg border border-line bg-surface shadow-pop animate-pop max-sm:fixed max-sm:inset-x-3 max-sm:top-auto max-sm:bottom-3 max-sm:mt-0">
                    {filter.type === 'select' && (
                        <OptionList
                            label={filter.label}
                            options={(filter.options ?? []).map((o) => ({ value: String(o.value), label: o.label }))}
                            current={values[filter.name]}
                            onPick={(v) => { set({ [filter.name]: v }); close(); }}
                        />
                    )}
                    {filter.type === 'boolean' && (
                        <OptionList
                            label={filter.label}
                            options={[
                                { value: '1', label: filter.true_label ?? t.yes },
                                { value: '0', label: filter.false_label ?? t.no },
                            ]}
                            current={values[filter.name]}
                            onPick={(v) => { set({ [filter.name]: v }); close(); }}
                        />
                    )}
                    {filter.type === 'belongs_to' && (
                        <RemoteOptions
                            path={path}
                            slug={slug}
                            name={filter.name}
                            label={filter.label}
                            current={values[filter.name]}
                            onPick={(v, l) => { set({ [filter.name]: v, [`${filter.name}.label`]: l }); close(); }}
                        />
                    )}
                    {filter.type === 'number_range' && (
                        <NumberRange
                            currency={filter.currency}
                            min={values[`${filter.name}.min`] ?? ''}
                            max={values[`${filter.name}.max`] ?? ''}
                            onApply={(min, max) => { set({ [`${filter.name}.min`]: min, [`${filter.name}.max`]: max }); close(); }}
                        />
                    )}
                    {filter.type === 'text' && (
                        <TextFilter value={values[filter.name] ?? ''} onApply={(v) => { set({ [filter.name]: v.trim() }); close(); }} />
                    )}
                    {filter.type === 'tags' && (
                        <TagFilter path={path} slug={slug} name={filter.name} value={values[filter.name] ?? ''} onApply={(v) => { set({ [filter.name]: v.trim() }); close(); }} />
                    )}
                    {filter.type === 'date_range' && (
                        <DateRange
                            from={values[`${filter.name}.from`] ?? ''}
                            to={values[`${filter.name}.to`] ?? ''}
                            onApply={(from, to) => { set({ [`${filter.name}.from`]: from, [`${filter.name}.to`]: to }); close(); }}
                        />
                    )}
                </div>
            )}
        </div>
    );
}

interface Choice {
    value: string;
    label: string;
}

// Lines draws the options of a filter; whatever has the focus moves through them.
function Lines({ id, options, current, keys, onPick }: { id: string; options: Choice[]; current?: string; keys: ReturnType<typeof useActive>; onPick: (v: string) => void }) {
    return options.map((o, i) => (
        <Option key={o.value} id={`${id}-${i}`} selected={o.value === current} active={i === keys.active} onHover={() => keys.setActive(i)} onPick={() => onPick(o.value)} className="justify-between gap-6">
            {o.label}
            {o.value === current && <Check className="size-4 text-accent" />}
        </Option>
    ));
}

function OptionList({ label, options, current, onPick }: { label: string; options: Choice[]; current?: string; onPick: (v: string) => void }) {
    const id = useId();
    const list = useRef<HTMLUListElement>(null);
    const keys = useActive(options.length, (i) => onPick(options[i]!.value), Math.max(0, options.findIndex((o) => o.value === current)));
    useEffect(() => list.current?.focus(), []);
    return (
        <ul
            ref={list}
            role="listbox"
            tabIndex={0}
            aria-label={label}
            aria-activedescendant={options.length ? `${id}-${keys.active}` : undefined}
            onKeyDown={keys.onKeyDown}
            className="max-h-72 overflow-auto py-1 focus-visible:outline-none"
        >
            <Lines id={id} options={options} current={current} keys={keys} onPick={onPick} />
        </ul>
    );
}

function RemoteOptions({ path, slug, name, label, current, onPick }: { path: string; slug: string; name: string; label: string; current?: string; onPick: (v: string, label: string) => void }) {
    const [query, setQuery] = useState('');
    const [debounced, setDebounced] = useState('');
    useEffect(() => {
        const timer = setTimeout(() => setDebounced(query.trim()), 200);
        return () => clearTimeout(timer);
    }, [query]);

    const options = useQuery({
        queryKey: ['options', slug, name, debounced],
        queryFn: () => fetchOptions(path, slug, name, { q: debounced }),
    });
    const list = (options.data?.data ?? []).map((o) => ({ value: String(o.value), label: o.label }));
    const id = useId();
    const pick = (v: string) => onPick(v, list.find((o) => o.value === v)?.label ?? v);
    // Enter waits for the answer to what was typed.
    const keys = useActive(list.length, (i) => debounced === query.trim() && pick(list[i]!.value));
    const { setActive } = keys;
    useEffect(() => setActive(0), [debounced, setActive]);

    return (
        <div>
            <label className="relative block border-b border-line">
                <span className="sr-only">{t.search}</span>
                <Search className="pointer-events-none absolute top-1/2 start-3 size-4 -translate-y-1/2 text-ink-faint" />
                <input
                    autoFocus
                    role="combobox"
                    aria-expanded
                    aria-controls={id}
                    aria-autocomplete="list"
                    aria-activedescendant={list[keys.active] ? `${id}-${keys.active}` : undefined}
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    onKeyDown={keys.onKeyDown}
                    placeholder={t.searchOptions}
                    className="h-9 w-full bg-transparent pe-3 ps-9 text-sm focus:outline-none"
                />
            </label>
            {options.isPending && <p className="flex justify-center py-3"><LoaderCircle className="size-4 animate-spin text-ink-faint" /></p>}
            {options.data?.data.length === 0 && <p role="status" className="px-3 py-2 text-sm text-ink-muted">{t.noOptions}</p>}
            <ul id={id} role="listbox" aria-label={label} className={list.length ? 'max-h-72 overflow-auto py-1' : ''}>
                <Lines id={id} options={list} current={current} keys={keys} onPick={pick} />
            </ul>
        </div>
    );
}

function DateRange({ from, to, onApply }: { from: string; to: string; onApply: (from: string, to: string) => void }) {
    const [a, setA] = useState(from);
    const [b, setB] = useState(to);
    const input = 'h-9 w-full rounded-md border border-line-strong bg-surface px-2 text-sm focus:border-accent focus:ring-2 focus:ring-accent/70 focus:outline-none';

    return (
        <form
            className="flex flex-col gap-3 p-3"
            onSubmit={(e) => {
                e.preventDefault();
                onApply(a, b);
            }}
        >
            <label className="flex flex-col gap-1 text-xs text-ink-muted">
                {t.from}
                <input type="date" value={a} max={b || undefined} onChange={(e) => setA(e.target.value)} className={input} />
            </label>
            <label className="flex flex-col gap-1 text-xs text-ink-muted">
                {t.to}
                <input type="date" value={b} min={a || undefined} onChange={(e) => setB(e.target.value)} className={input} />
            </label>
            <button type="submit" className="h-8 rounded-md bg-ink text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90">{t.apply}</button>
        </form>
    );
}

const popInput = 'h-9 w-full rounded-md border border-line-strong bg-surface px-2 text-sm focus:border-accent focus:ring-2 focus:ring-accent/70 focus:outline-none';

function NumberRange({ currency, min, max, onApply }: { currency?: string; min: string; max: string; onApply: (min: string, max: string) => void }) {
    const shown = (s: string) => {
        if (!currency) return numberText(s);
        const minor = toMinor(s, currency, '.');
        return typeof minor === 'number' ? amountText(minor, currency) : s;
    };
    const [a, setA] = useState(shown(min));
    const [b, setB] = useState(shown(max));
    const [wrong, setWrong] = useState<('min' | 'max')[]>([]);
    const errorId = useId();
    const clean = (s: string) => {
        const n = typedNumber(s);
        if (!currency) return n;
        return typeof toMinor(n, currency, '.') === 'number' ? amountParam(n, currency, '.') : amountParam(s, currency);
    };
    const unit = currency ? ` (${currencySymbol(currency)})` : '';
    const apply = () => {
        const from = clean(a);
        const to = clean(b);
        // The server leaves out an end it cannot read, and the list would
        // show every record under a filter that looks set.
        const bad = (s: string) => s !== '' && !isNumber(typedNumber(s));
        const ends: ('min' | 'max')[] = [];
        if (bad(from)) ends.push('min');
        if (bad(to)) ends.push('max');
        setWrong(ends);
        if (ends.length === 0) onApply(from, to);
    };
    const end = (which: 'min' | 'max') => ({
        'aria-invalid': wrong.includes(which) || undefined,
        'aria-describedby': wrong.includes(which) ? errorId : undefined,
        className: `${popInput} ${wrong.includes(which) ? 'border-danger' : ''}`,
    });
    return (
        <form className="flex flex-col gap-3 p-3" onSubmit={(e) => { e.preventDefault(); apply(); }}>
            <div className="flex items-end gap-2">
                <label className="flex flex-1 flex-col gap-1 text-xs text-ink-muted">
                    {t.min + unit}
                    <input autoFocus inputMode="decimal" value={a} onChange={(e) => setA(e.target.value)} {...end('min')} />
                </label>
                <span className="pb-2 text-ink-faint">–</span>
                <label className="flex flex-1 flex-col gap-1 text-xs text-ink-muted">
                    {t.max + unit}
                    <input inputMode="decimal" value={b} onChange={(e) => setB(e.target.value)} {...end('max')} />
                </label>
            </div>
            {wrong.length > 0 && <p id={errorId} role="alert" className="text-xs text-danger">{t.rule('number')}</p>}
            <button type="submit" className="h-8 rounded-md bg-ink text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90">{t.apply}</button>
        </form>
    );
}

// TagFilter picks one tag of a Shared pool, suggesting the tags in use.
function TagFilter({ path, slug, name, value, onApply }: { path: string; slug: string; name: string; value: string; onApply: (v: string) => void }) {
    const [v, setV] = useState(value);
    const listId = useId();
    const suggestions = useTagSuggestions(true, path, slug, name, v);
    return (
        <form className="flex flex-col gap-3 p-3" onSubmit={(e) => { e.preventDefault(); onApply(v); }}>
            <label className="flex flex-col gap-1 text-xs text-ink-muted">
                {t.tag}
                <input autoFocus value={v} list={listId} autoComplete="off" onChange={(e) => setV(e.target.value)} className={popInput} />
                <datalist id={listId}>
                    {suggestions.map((s) => <option key={s} value={s} />)}
                </datalist>
            </label>
            <button type="submit" className="h-8 rounded-md bg-ink text-sm font-medium text-canvas">{t.apply}</button>
        </form>
    );
}

function TextFilter({ value, onApply }: { value: string; onApply: (v: string) => void }) {
    const [v, setV] = useState(value);
    return (
        <form className="flex flex-col gap-3 p-3" onSubmit={(e) => { e.preventDefault(); onApply(v); }}>
            <label className="flex flex-col gap-1 text-xs text-ink-muted">
                {t.contains}
                <input autoFocus value={v} onChange={(e) => setV(e.target.value)} className={popInput} />
            </label>
            <button type="submit" className="h-8 rounded-md bg-ink text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90">{t.apply}</button>
        </form>
    );
}

const shortDate = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' });

function summarize(filter: FilterSpec, values: FilterValues, label?: string): string | undefined {
    switch (filter.type) {
        case 'select': {
            const v = values[filter.name];
            return v === undefined ? undefined : (filter.options?.find((o) => String(o.value) === v)?.label ?? v);
        }
        case 'boolean': {
            const v = values[filter.name];
            if (v === undefined) return undefined;
            return v === '1' ? (filter.true_label ?? t.yes) : (filter.false_label ?? t.no);
        }
        case 'belongs_to': {
            const v = values[filter.name];
            return v === undefined ? undefined : (values[`${filter.name}.label`] ?? label ?? `#${v}`);
        }
        case 'number_range': {
            const written = (v?: string) => {
                if (!v || !filter.currency) return v && formatNumber(v);
                const minor = toMinor(v, filter.currency, '.');
                return typeof minor === 'number' ? formatMoney(minor, filter.currency) : v;
            };
            const lo = written(values[`${filter.name}.min`]);
            const hi = written(values[`${filter.name}.max`]);
            if (!lo && !hi) return undefined;
            if (lo && hi) return `${lo} – ${hi}`;
            return lo ? `≥ ${lo}` : `≤ ${hi}`;
        }
        case 'text':
        case 'tags': {
            const v = values[filter.name];
            return v === undefined ? undefined : `“${v}”`;
        }
        case 'date_range': {
            const from = values[`${filter.name}.from`];
            const to = values[`${filter.name}.to`];
            if (!from && !to) return undefined;
            // One that is no date, "20266-01-01" or an address cut short, is
            // shown as it is: to format it would take the whole page down.
            const fmt = (d: string) => {
                const day = new Date(`${d}T00:00:00`);
                return Number.isNaN(day.getTime()) ? d : shortDate.format(day);
            };
            if (from && to) return `${fmt(from)} – ${fmt(to)}`;
            return from ? `≥ ${fmt(from)}` : `≤ ${fmt(to!)}`;
        }
    }
}
