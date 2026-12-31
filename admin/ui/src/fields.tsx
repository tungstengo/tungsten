// One input per field type. Adding a field type means adding a Go builder
// in admin/field and a case here.

import { useMutation, useQuery } from '@tanstack/react-query';
import { Check, ChevronsUpDown, FileText, ImageUp, LoaderCircle, Search, Upload, X } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';

import { ApiError, fetchOptions, uploadFile, type FieldSpec } from './api';
import { Gallery, RichText } from './fields-rich';
import { clockOf, momentOf } from './clock';
import { MediaInput } from './fields-media';
import { CheckboxListInput, ColorInput, KeyValueInput, MarkdownInput, MoneyInput, NumberInput, RadioCards, SlugInput, TagsInput } from './fields-extra';
import { t } from './i18n';
import { Boundary, useExtension } from './extensions';
import { isTranslations, useContentLocale } from './contentLocale';
import { Option } from './options';
import { useUploadKey } from './uploads';

const inputClass =
    'adm-input h-9 w-full rounded-md border bg-surface px-3 text-sm placeholder:text-ink-faint focus:ring-2 focus:outline-none disabled:opacity-60';
const okBorder = 'border-line-strong focus:border-accent focus:ring-accent/70';
const badBorder = 'border-danger focus:border-danger focus:ring-danger/60';

export interface InputProps {
    field: FieldSpec;
    id: string;
    value: unknown;
    onChange: (value: unknown) => void;
    onBlur: () => void;
    invalid: boolean;
    describedBy?: string;
    // For BelongsTo: where to search and the current value's label.
    path: string;
    slug: string;
    label?: string;
    // optionsFrom is where a BelongsTo asks for its records when the form is
    // no resource's, such as a page's.
    optionsFrom?: string;
    // For BelongsToMany: the current rows' labels.
    choices?: { value: unknown; label: string }[];
    // For File: the current file's public URL; urls holds every file URL of
    // the record, a Multiple field's keyed "name|path".
    fileURL?: string;
    urls?: Record<string, string>;
}

// FieldInput draws the app's component for a field that names one, and the
// built-in input otherwise or when that component fails.
export function FieldInput(props: InputProps) {
    if (props.field.translatable) return <TranslatableInput {...props} />;
    return <OneInput {...props} />;
}

// TranslatableInput shows a Translatable field in the content language
// picked above the form, keeping the other languages as they are.
function TranslatableInput(props: InputProps) {
    const { current, fallback } = useContentLocale();
    const all = isTranslations(props.value) ? props.value : typeof props.value === 'string' && props.value ? { [fallback]: props.value } : {};
    const hint = current !== fallback ? all[fallback] : undefined;
    return (
        <div className="relative">
            <OneInput
                {...props}
                key={current}
                field={{ ...props.field, placeholder: hint || props.field.placeholder }}
                value={all[current] ?? ''}
                onChange={(v) => props.onChange({ ...all, [current]: typeof v === 'string' ? v : String(v ?? '') })}
            />
            <span aria-hidden className="pointer-events-none absolute top-2 end-2 rounded bg-surface-sunken px-1 text-[10px] font-semibold tracking-wide text-ink-faint uppercase">{current}</span>
        </div>
    );
}

function OneInput(props: InputProps) {
    const Custom = useExtension<CustomFieldProps>('field', props.field.component);
    if (!Custom) return <BuiltinInput {...props} />;
    const { field, id, value, onChange, onBlur, invalid, describedBy } = props;
    return (
        <Boundary name={field.component!} fallback={<BuiltinInput {...props} />}>
            <Custom field={field} id={id} value={value} onChange={onChange} onBlur={onBlur} invalid={invalid} describedBy={describedBy} />
        </Boundary>
    );
}

// CustomFieldProps is what an app's field component gets.
export interface CustomFieldProps {
    field: FieldSpec;
    id: string;
    value: unknown;
    onChange: (value: unknown) => void;
    onBlur: () => void;
    invalid: boolean;
    describedBy?: string;
}

function BuiltinInput(props: InputProps) {
    const { field, id, value, onChange, onBlur, invalid, describedBy } = props;
    const common = {
        id,
        name: field.name,
        onBlur,
        'aria-invalid': invalid || undefined,
        'aria-describedby': describedBy,
        className: `${inputClass} ${invalid ? badBorder : okBorder}`,
    };
    const text = value === null || value === undefined ? '' : String(value);

    const extra = { ...props, inputClass: `${inputClass} ${invalid ? badBorder : okBorder}` };

    switch (field.type) {
        case 'radio':
            return <RadioCards {...extra} />;
        case 'tags':
            return <TagsInput {...extra} />;
        case 'checkbox_list':
            return <CheckboxListInput {...extra} />;
        case 'money':
            return <MoneyInput {...extra} />;
        case 'time':
            return <input {...common} type="time" value={text.slice(0, 5)} onChange={(e) => onChange(e.target.value)} className={`${common.className} max-w-40`} />;
        case 'key_value':
            return <KeyValueInput {...extra} />;
        case 'markdown':
            return <MarkdownInput {...extra} />;
        case 'color':
            return <ColorInput {...extra} />;
        case 'slug':
            return <SlugInput {...extra} />;
        case 'textarea':
            return (
                <textarea
                    {...common}
                    rows={4}
                    value={text}
                    placeholder={field.placeholder}
                    dir="auto"
                    onChange={(e) => onChange(e.target.value)}
                    className={`${common.className} h-auto py-2 leading-relaxed`}
                />
            );
        case 'select':
            return (
                <div className="relative">
                    <select {...common} value={text} onChange={(e) => onChange(e.target.value)} className={`${common.className} pe-9 ${text ? '' : 'text-ink-faint'}`}>
                        <option value="">{field.placeholder ?? t.choose}</option>
                        {field.options?.map((o) => (
                            <option key={String(o.value)} value={String(o.value)} className="text-ink">{o.label}</option>
                        ))}
                    </select>
                    <ChevronsUpDown className="pointer-events-none absolute top-1/2 end-3 size-4 -translate-y-1/2 text-ink-faint" />
                </div>
            );
        case 'toggle':
            return <Toggle id={id} checked={value === true} onChange={onChange} describedBy={describedBy} />;
        case 'belongs_to':
            return <BelongsTo {...props} />;
        case 'belongs_to_many':
            return <BelongsToMany {...props} />;
        case 'file':
            return field.multiple ? <Gallery {...props} /> : <FileInput {...props} />;
        case 'media':
            return <MediaInput {...props} />;
        case 'rich_text':
            return <RichText {...props} />;
        case 'number':
            return <NumberInput {...extra} />;
        case 'date':
            return <input {...common} type="date" value={text.slice(0, 10)} onChange={(e) => onChange(e.target.value)} />;
        case 'datetime':
            return <input {...common} type="datetime-local" value={clockOf(value)} onChange={(e) => onChange(momentOf(e.target.value))} />;
        default:
            // No maxLength: the browser counts an emoji as two and cuts the
            // text short without a word. The server counts characters as
            // the database does and names the limit.
            return (
                <input
                    {...common}
                    type={field.type === 'email' ? 'email' : field.type === 'password' ? 'password' : 'text'}
                    // By its first letter: a phone number or a time range
                    // reads left to right in an Arabic panel, a name does not.
                    dir={field.type === 'text' ? 'auto' : undefined}
                    autoComplete={field.type !== 'password' ? undefined : field.current_password ? 'current-password' : 'new-password'}
                    value={text}
                    placeholder={field.placeholder}
                    onChange={(e) => onChange(e.target.value)}
                />
            );
    }
}

function Toggle({ id, checked, onChange, describedBy }: { id: string; checked: boolean; onChange: (v: boolean) => void; describedBy?: string }) {
    return (
        <button
            id={id}
            type="button"
            role="switch"
            aria-checked={checked}
            aria-describedby={describedBy}
            onClick={() => onChange(!checked)}
            className="group inline-flex items-center gap-2.5 text-sm"
        >
            <span className={`relative h-5 w-9 rounded-full transition-colors ${checked ? 'bg-accent' : 'bg-line-strong'}`}>
                <span className={`absolute top-0.5 start-0.5 size-4 rounded-full bg-white shadow-sm transition-transform ${checked ? 'translate-x-4 rtl:-translate-x-4' : ''}`} />
            </span>
            <span className="text-ink-muted">{checked ? t.on : t.off}</span>
        </button>
    );
}

// BelongsTo is a searchable picker over the related resource's rows.
function BelongsTo({ field, id, value, onChange, onBlur, invalid, describedBy, path, slug, label, optionsFrom }: InputProps) {
    const [open, setOpen] = useState(false);
    const [query, setQuery] = useState('');
    const [debounced, setDebounced] = useState('');
    const [picked, setPicked] = useState<string | undefined>(label);
    const listId = useId();
    const root = useRef<HTMLDivElement>(null);

    useEffect(() => setPicked(label), [label]);
    // A value that arrived without its label (e.g. prefilled from ?category_id=4) is looked up once.
    const known = value !== '' && value != null && picked === undefined;
    const lookup = useQuery({
        queryKey: ['options', optionsFrom ?? slug, field.name, 'ids', String(value)],
        queryFn: () => fetchOptions(path, slug, field.name, { ids: [String(value)] }, optionsFrom),
        enabled: known,
    });
    useEffect(() => {
        const hit = lookup.data?.data.find((o) => String(o.value) === String(value));
        if (hit && picked === undefined) setPicked(hit.label);
    }, [lookup.data, value, picked]);
    useEffect(() => {
        const timer = setTimeout(() => setDebounced(query.trim()), 200);
        return () => clearTimeout(timer);
    }, [query]);

    useEffect(() => {
        if (!open) return;
        const close = (e: MouseEvent) => {
            if (!root.current?.contains(e.target as Node)) {
                setOpen(false);
                onBlur();
            }
        };
        document.addEventListener('mousedown', close);
        return () => document.removeEventListener('mousedown', close);
    }, [open, onBlur]);

    const options = useQuery({
        queryKey: ['options', optionsFrom ?? slug, field.name, debounced],
        queryFn: () => fetchOptions(path, slug, field.name, { q: debounced }, optionsFrom),
        enabled: open,
    });

    const current = value === null || value === undefined || value === '' ? undefined : String(value);

    // What the list offers, in order: "Choose…" to clear an optional value,
    // then the matches. The keyboard moves through the same list.
    const rows: { key: string; label: React.ReactNode; selected: boolean; pick: () => void }[] = [];
    if (!field.rules.required && current && query.trim() === '') {
        rows.push({ key: '', label: <span className="text-ink-muted">{t.choose}</span>, selected: false, pick: () => { onChange(null); setPicked(undefined); } });
    }
    for (const o of options.data?.data ?? []) {
        rows.push({ key: String(o.value), label: o.label, selected: String(o.value) === current, pick: () => { onChange(o.value); setPicked(o.label); } });
    }
    const [active, setActive] = useState(0);
    // A new search starts at its first match.
    useEffect(() => setActive(0), [debounced, open]);
    const button = useRef<HTMLButtonElement>(null);
    const choose = (row: (typeof rows)[number]) => {
        row.pick();
        setOpen(false);
        onBlur();
        button.current?.focus();
    };
    const toggleOpen = (next: boolean) => {
        // Each opening starts with an empty search, not the last one's.
        if (next) setQuery('');
        setOpen(next);
    };
    const optionId = (i: number) => `${listId}-${i}`;
    // Enter pressed before the list caught up with what was typed picks
    // from the answer to that search, once it comes.
    const [enterPending, setEnterPending] = useState(false);
    const caughtUp = debounced === query.trim() && !options.isFetching && !!options.data;
    const latest = useRef({ rows, active, choose });
    latest.current = { rows, active, choose };
    useEffect(() => {
        if (!enterPending || !caughtUp) return;
        setEnterPending(false);
        const { rows, active, choose } = latest.current;
        if (rows[active]) choose(rows[active]);
    }, [enterPending, caughtUp]);

    return (
        <div ref={root} className="relative">
            <button
                ref={button}
                id={id}
                type="button"
                aria-haspopup="listbox"
                aria-expanded={open}
                aria-controls={listId}
                aria-invalid={invalid || undefined}
                aria-describedby={describedBy}
                onClick={() => toggleOpen(!open)}
                onKeyDown={(e) => {
                    if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && !open) {
                        e.preventDefault();
                        toggleOpen(true);
                    }
                }}
                className={`${inputClass} ${invalid ? badBorder : okBorder} flex items-center justify-between text-start`}
            >
                <span className={current ? '' : 'text-ink-faint'}>{current ? (picked ?? `#${current}`) : (field.placeholder ?? t.choose)}</span>
                <ChevronsUpDown className="size-4 text-ink-faint" />
            </button>

            {open && (
                <div className="absolute z-20 mt-1 w-full overflow-hidden rounded-md border border-line bg-surface shadow-pop animate-pop">
                    <label className="relative block border-b border-line">
                        <span className="sr-only">{t.search}</span>
                        <Search className="pointer-events-none absolute top-1/2 start-3 size-4 -translate-y-1/2 text-ink-faint" />
                        <input
                            autoFocus
                            role="combobox"
                            aria-expanded
                            aria-controls={listId}
                            aria-autocomplete="list"
                            aria-activedescendant={rows[active] ? optionId(active) : undefined}
                            value={query}
                            onChange={(e) => setQuery(e.target.value)}
                            onKeyDown={(e) => {
                                if (e.key === 'ArrowDown') {
                                    e.preventDefault();
                                    setActive((a) => Math.min(a + 1, rows.length - 1));
                                } else if (e.key === 'ArrowUp') {
                                    e.preventDefault();
                                    setActive((a) => Math.max(a - 1, 0));
                                } else if (e.key === 'Enter') {
                                    // Enter picks; it never submits the form behind the list.
                                    e.preventDefault();
                                    if (!caughtUp) setEnterPending(true);
                                    else if (rows[active]) choose(rows[active]);
                                } else if (e.key === 'Escape') {
                                    e.preventDefault();
                                    e.stopPropagation();
                                    setOpen(false);
                                    button.current?.focus();
                                } else if (e.key === 'Tab') {
                                    setOpen(false);
                                    onBlur();
                                }
                            }}
                            placeholder={t.searchOptions}
                            className="h-9 w-full bg-transparent pe-3 ps-9 text-sm focus:outline-none"
                        />
                    </label>
                    {options.isPending && <p className="flex justify-center py-3"><LoaderCircle className="size-4 animate-spin text-ink-faint" /></p>}
                    {options.data?.data.length === 0 && <p role="status" className="px-3 py-2 text-sm text-ink-muted">{t.noOptions}</p>}
                    <ul id={listId} role="listbox" aria-label={field.label} className={rows.length ? 'max-h-60 overflow-auto py-1' : ''}>
                        {rows.map((row, i) => (
                            <Option key={row.key} id={optionId(i)} selected={row.selected} active={i === active} onHover={() => setActive(i)} onPick={() => choose(row)} className="justify-between">
                                {row.label}
                                {row.selected && <Check className="size-4 text-accent" />}
                            </Option>
                        ))}
                    </ul>
                </div>
            )}
        </div>
    );
}

// idsOf reads a BelongsToMany value: a list of ids, as strings.
export const idsOf = (value: unknown): string[] => (Array.isArray(value) ? value.map(String) : []);

// BelongsToMany picks any number of the related resource's rows: chips for
// the picked ones, and a search list that stays open while picking.
function BelongsToMany({ field, id, value, onChange, onBlur, invalid, describedBy, path, slug, choices }: InputProps) {
    const picked = idsOf(value);
    const [names, setNames] = useState<Record<string, string>>(() => Object.fromEntries((choices ?? []).map((c) => [String(c.value), c.label])));
    const [open, setOpen] = useState(false);
    const [query, setQuery] = useState('');
    const [debounced, setDebounced] = useState('');
    const [active, setActive] = useState(0);
    const listId = useId();
    const root = useRef<HTMLDivElement>(null);
    const input = useRef<HTMLInputElement>(null);

    useEffect(() => {
        const timer = setTimeout(() => setDebounced(query.trim()), 200);
        return () => clearTimeout(timer);
    }, [query]);
    useEffect(() => {
        if (!open) return;
        const close = (e: MouseEvent) => {
            if (!root.current?.contains(e.target as Node)) {
                setOpen(false);
                onBlur();
            }
        };
        document.addEventListener('mousedown', close);
        return () => document.removeEventListener('mousedown', close);
    }, [open, onBlur]);

    // Ids that arrived without a label (e.g. a prefilled value) are looked up once.
    const unknown = picked.filter((p) => names[p] === undefined);
    const lookup = useQuery({
        queryKey: ['options', slug, field.name, 'ids', unknown.join(',')],
        queryFn: () => fetchOptions(path, slug, field.name, { ids: unknown }),
        enabled: unknown.length > 0,
    });
    useEffect(() => {
        if (lookup.data) setNames((n) => ({ ...n, ...Object.fromEntries(lookup.data.data.map((o) => [String(o.value), o.label])) }));
    }, [lookup.data]);

    const options = useQuery({
        queryKey: ['options', slug, field.name, debounced],
        queryFn: () => fetchOptions(path, slug, field.name, { q: debounced }),
        enabled: open,
    });
    const list = options.data?.data ?? [];
    useEffect(() => setActive(0), [debounced]);

    const toggle = (o: { value: unknown; label: string }) => {
        const v = String(o.value);
        setNames((n) => ({ ...n, [v]: o.label }));
        onChange(picked.includes(v) ? picked.filter((p) => p !== v) : [...picked, v]);
        setQuery('');
        input.current?.focus();
    };
    // As in BelongsTo: Enter pressed before the list caught up with what was
    // typed picks from the answer to that search, once it comes.
    const [enterPending, setEnterPending] = useState(false);
    const caughtUp = debounced === query.trim() && !options.isFetching && !!options.data;
    const latest = useRef({ list, active, toggle });
    latest.current = { list, active, toggle };
    useEffect(() => {
        if (!enterPending || !caughtUp) return;
        setEnterPending(false);
        const { list, active, toggle } = latest.current;
        if (list[active]) toggle(list[active]);
    }, [enterPending, caughtUp]);

    return (
        <div ref={root} className="relative">
            <div
                onClick={() => {
                    setOpen(true);
                    input.current?.focus();
                }}
                className={`adm-input flex min-h-9 w-full cursor-text flex-wrap items-center gap-1.5 rounded-md border bg-surface px-1.5 py-1 focus-within:ring-2 ${
                    invalid ? 'border-danger focus-within:ring-danger/60' : 'border-line-strong focus-within:border-accent focus-within:ring-accent/70'
                }`}
            >
                {picked.map((p) => (
                    <span key={p} className="inline-flex h-6 items-center gap-1 rounded bg-accent/10 pe-1 ps-2 text-[13px] text-ink">
                        {names[p] ?? `#${p}`}
                        <button
                            type="button"
                            aria-label={t.removeItem(names[p] ?? p)}
                            onClick={(e) => {
                                e.stopPropagation();
                                onChange(picked.filter((x) => x !== p));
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
                    role="combobox"
                    aria-expanded={open}
                    aria-controls={listId}
                    aria-autocomplete="list"
                    aria-activedescendant={open && list[active] ? `${listId}-${active}` : undefined}
                    aria-invalid={invalid || undefined}
                    aria-describedby={describedBy}
                    value={query}
                    placeholder={picked.length ? '' : (field.placeholder ?? t.searchOptions)}
                    onFocus={() => setOpen(true)}
                    onChange={(e) => {
                        setQuery(e.target.value);
                        setActive(0);
                        setOpen(true);
                    }}
                    onKeyDown={(e) => {
                        if (e.key === 'ArrowDown') {
                            e.preventDefault();
                            setOpen(true);
                            setActive((a) => Math.min(a + 1, list.length - 1));
                        } else if (e.key === 'ArrowUp') {
                            e.preventDefault();
                            setActive((a) => Math.max(a - 1, 0));
                        } else if (e.key === 'Enter') {
                            e.preventDefault();
                            if (!open) return;
                            // With nothing typed it is the second Enter of two, not a choice.
                            if (!caughtUp) setEnterPending(query.trim() !== '');
                            else if (list[active]) toggle(list[active]);
                        } else if (e.key === 'Escape') {
                            setEnterPending(false);
                            if (open) e.stopPropagation();
                            setOpen(false);
                        } else if (e.key === 'Backspace' && query === '' && picked.length) {
                            onChange(picked.slice(0, -1));
                        }
                    }}
                    className="h-7 min-w-32 flex-1 bg-transparent px-1.5 text-sm placeholder:text-ink-faint focus:outline-none"
                />
                <ChevronsUpDown className="me-1.5 ms-auto size-4 shrink-0 text-ink-faint" />
            </div>

            {open && (
                <div className="absolute z-20 mt-1 w-full overflow-hidden rounded-md border border-line bg-surface shadow-pop animate-pop">
                    {options.isPending && <p className="flex justify-center py-3"><LoaderCircle className="size-4 animate-spin text-ink-faint" /></p>}
                    {options.data && list.length === 0 && <p role="status" className="px-3 py-2 text-sm text-ink-muted">{t.noOptions}</p>}
                    <ul id={listId} role="listbox" aria-label={field.label} aria-multiselectable="true" className={list.length ? 'max-h-60 overflow-auto py-1' : ''}>
                        {list.map((o, i) => {
                            const on = picked.includes(String(o.value));
                            return (
                                <Option key={String(o.value)} id={`${listId}-${i}`} selected={on} active={i === active} onHover={() => setActive(i)} onPick={() => toggle(o)} className="gap-2.5">
                                    <span className={`grid size-4 shrink-0 place-items-center rounded border ${on ? 'border-accent bg-accent text-on-accent' : 'border-line-strong'}`}>
                                        {on && <Check className="size-3" strokeWidth={3} />}
                                    </span>
                                    {o.label}
                                </Option>
                            );
                        })}
                    </ul>
                </div>
            )}
        </div>
    );
}

// FileInput uploads as soon as a file is chosen or dropped, then holds the
// stored path as the field's value; saving the form saves the path.
function FileInput({ field, id, value, onChange, invalid, describedBy, path, slug, fileURL }: InputProps) {
    const [preview, setPreview] = useState(fileURL);
    const [error, setError] = useState<string>();
    const [dragging, setDragging] = useState(false);
    const picker = useRef<HTMLInputElement>(null);
    useEffect(() => setPreview(fileURL), [fileURL]);

    // Only the last file picked counts: an upload that a later one follows, or
    // whose field is emptied meanwhile, is given up. It could end last.
    const running = useRef<AbortController>(null);
    const upload = useMutation({
        mutationKey: useUploadKey(),
        mutationFn: ({ file, signal }: { file: File; signal: AbortSignal }) => uploadFile(path, slug, field.name, file, signal),
        onSuccess: (res, { signal }) => {
            if (signal.aborted) return;
            setError(undefined);
            setPreview(res.url);
            onChange(res.path);
        },
        onError: (err, { signal }) => {
            if (signal.aborted) return;
            const first = err instanceof ApiError ? err.errors.file?.[0] : undefined;
            setError(first ? t.rule(first.rule, first.value) : err.message);
        },
    });

    const pick = (files: FileList | null) => {
        const file = files?.[0];
        if (!file) return;
        running.current?.abort();
        running.current = new AbortController();
        upload.mutate({ file, signal: running.current.signal });
    };
    const remove = () => {
        running.current?.abort();
        onChange(null);
        setPreview(undefined);
    };

    const current = typeof value === 'string' && value !== '' ? value : undefined;
    const name = current?.split('/').pop();

    return (
        <div>
            <input
                ref={picker}
                id={id}
                type="file"
                accept={field.image ? 'image/*' : undefined}
                aria-describedby={describedBy}
                aria-invalid={invalid || undefined}
                // The keyboard's way in: hidden, it is still a stop in the
                // tab order, and the box after it shows its focus ring.
                className="peer sr-only"
                onChange={(e) => {
                    pick(e.target.files);
                    e.target.value = '';
                }}
            />
            {current ? (
                <div className={`flex items-center gap-3 rounded-md border p-2 peer-focus-visible:ring-2 ${invalid ? 'border-danger peer-focus-visible:ring-danger/60' : 'border-line-strong peer-focus-visible:border-accent peer-focus-visible:ring-accent/70'}`}>
                    {field.image && preview ? (
                        <img src={preview} alt="" className="size-14 shrink-0 rounded-md border border-line object-cover" />
                    ) : (
                        <span className="grid size-14 shrink-0 place-items-center rounded-md bg-surface-sunken"><FileText className="size-5 text-ink-faint" /></span>
                    )}
                    <span className="min-w-0 flex-1 truncate text-sm text-ink-muted">
                        {preview ? <a href={preview} target="_blank" rel="noreferrer" className="hover:text-ink hover:underline">{name}</a> : name}
                    </span>
                    {upload.isPending && <LoaderCircle className="size-4 animate-spin text-ink-faint" />}
                    <button type="button" onClick={() => picker.current?.click()} className="h-8 rounded-md px-2.5 text-sm font-medium hover:bg-surface-sunken">
                        {t.change}
                    </button>
                    <button type="button" onClick={remove} className="h-8 rounded-md px-2.5 text-sm font-medium text-danger hover:bg-danger-soft">
                        {t.removeFile}
                    </button>
                </div>
            ) : (
                <div
                    onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
                    onDragLeave={() => setDragging(false)}
                    onDrop={(e) => { e.preventDefault(); setDragging(false); pick(e.dataTransfer.files); }}
                    onClick={() => picker.current?.click()}
                    className={`flex cursor-pointer flex-col items-center gap-1.5 rounded-md border border-dashed px-4 py-6 text-center transition-colors peer-focus-visible:border-accent peer-focus-visible:ring-2 peer-focus-visible:ring-accent/70 ${
                        dragging ? 'border-accent bg-accent-soft' : invalid ? 'border-danger' : 'border-line-strong hover:bg-surface-sunken/50'
                    }`}
                >
                    {upload.isPending ? (
                        <>
                            <LoaderCircle className="size-5 animate-spin text-ink-faint" />
                            <span className="text-sm text-ink-muted">{t.uploading}</span>
                        </>
                    ) : (
                        <>
                            {field.image ? <ImageUp className="size-5 text-ink-faint" /> : <Upload className="size-5 text-ink-faint" />}
                            <span className="text-sm">{t.dropFile(!!field.image)}</span>
                            {field.max_kb ? <span className="text-xs text-ink-faint">{t.maxSize(field.max_kb)}</span> : null}
                        </>
                    )}
                </div>
            )}
            {error && <p className="mt-1.5 text-sm text-danger">{error}</p>}
        </div>
    );
}
