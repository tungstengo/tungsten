// InlineEdit changes one value right in the table, for a column marked
// Editable. It saves through the same PATCH as the edit form, so the
// field's rules and the resource's Can decide, and shows the row's new
// value at once, rolling back if the server refuses.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Pencil } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';

import { ApiError, updateRecord, type ColumnSpec, type FieldSpec, type ListPage, type Row } from './api';
import { Cell } from './cells';
import { isTranslations, useContentLocale } from './contentLocale';
import { t } from './i18n';
import { withCell, withoutCell } from './listCell';
import { amountText, toMinor } from './money';
import { numberText, typedNumber } from './numbers';
import { afterWrite } from './refresh';

// The form fields a cell edits; the server refuses other Editable columns
// at startup.
export const inlineTypes = ['text', 'email', 'number', 'money', 'select'];

export function InlineEdit({ path, slug, row, column, field, listKey, disabled, notify, label }: {
    path: string;
    slug: string;
    row: Row;
    column: ColumnSpec;
    field: FieldSpec;
    listKey: unknown[];
    disabled?: boolean;
    notify: (message: string, failed?: boolean) => void;
    label?: string;
}) {
    const queries = useQueryClient();
    const id = useId();
    const value = row[column.name];
    // Plain text saved over a Translatable value is the default language's,
    // so that is what the box holds, whichever language the cell shows.
    const { fallback, locales } = useContentLocale();
    const held = field.translatable && isTranslations(value) ? value[fallback] : value;
    const [editing, setEditing] = useState(false);
    const [draft, setDraft] = useState('');
    const [error, setError] = useState('');
    const input = useRef<HTMLInputElement & HTMLSelectElement>(null);

    const asText = (v: unknown) => {
        if (field.type === 'money') return amountText(v, field.currency);
        if (field.type === 'number') return numberText(v);
        return v === null || v === undefined ? '' : String(v);
    };
    const parsed = (text: string): unknown => {
        if (field.type === 'money') return toMinor(text, field.currency);
        if (field.type === 'number') return typedNumber(text) || null;
        // Nothing at all would empty every language.
        return text.trim() === '' && !field.translatable ? null : text.trim();
    };

    // An amount such as "1.250,50" goes to the server as it was typed. It is
    // not the number the list holds: shown as one it would be another price,
    // which the next visit to the cell would save.
    const unread = (next: unknown) => field.type === 'money' && typeof next === 'string';

    useEffect(() => {
        if (editing) input.current?.focus();
        if (editing && input.current instanceof HTMLInputElement) input.current.select();
    }, [editing]);

    const save = useMutation({
        mutationFn: (next: unknown) => updateRecord(path, slug, String(row.id), { [column.name]: next }),
        onMutate: (next) => {
            if (unread(next)) return undefined;
            const shown = field.translatable ? { ...(isTranslations(value) ? value : {}), [fallback]: next } : next;
            queries.setQueryData<ListPage>(listKey, (page) => withCell(page, row.id, column.name, shown));
            return { shown, was: value };
        },
        onSuccess: async (_saved, next) => {
            // What the server made of the text is in the list it reads again.
            if (unread(next)) await afterWrite(queries);
            setEditing(false);
        },
        onError: (err, _next, ctx) => {
            if (ctx) queries.setQueryData<ListPage>(listKey, (page) => withoutCell(page, row.id, column.name, ctx.shown, ctx.was));
            const rule = err instanceof ApiError ? err.errors[column.name]?.[0] : undefined;
            if (rule) {
                // Keep the input open with what was typed, so it can be fixed.
                setError(t.rule(rule.rule, rule.value));
                return;
            }
            setEditing(false);
            const told = err instanceof ApiError && (err.status === 403 || (err.status === 422 && !err.onFields));
            notify(told && err.message ? err.message : t.toggleFailed, true);
        },
        onSettled: () => void afterWrite(queries, { inPlace: true }),
    });

    const commit = () => {
        if (save.isPending) return;
        const next = parsed(draft);
        if (String(next ?? '') === String(held ?? '')) {
            setEditing(false);
            setError('');
            return;
        }
        setError('');
        save.mutate(next);
    };
    const cancel = () => {
        setEditing(false);
        setError('');
    };

    if (!editing) {
        return (
            <button
                type="button"
                disabled={disabled}
                onClick={(e) => {
                    e.stopPropagation();
                    setDraft(asText(held));
                    setEditing(true);
                }}
                // Named by what it shows, then by what it does: "Lisbon, Edit City".
                id={id}
                aria-label={t.editValue(column.label || field.label)}
                aria-labelledby={`${id}-value ${id}`}
                className={`group/edit -mx-1.5 inline-flex items-center whitespace-nowrap gap-1.5 rounded px-1.5 py-0.5 text-start hover:bg-surface-sunken focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none ${
                    column.type === 'number' || column.type === 'money' ? 'justify-end' : ''
                }`}
            >
                <span id={`${id}-value`}>
                    {value === null || value === undefined || value === '' ? <span className="text-ink-faint">—</span> : <Cell column={column} value={value} label={label} />}
                </span>
                <Pencil className="size-3 shrink-0 text-ink-faint opacity-0 transition-opacity group-hover/edit:opacity-100 group-focus-visible/edit:opacity-100" aria-hidden />
            </button>
        );
    }

    const keys = (e: React.KeyboardEvent) => {
        e.stopPropagation();
        if (e.key === 'Enter') {
            e.preventDefault();
            commit();
        }
        if (e.key === 'Escape') {
            e.preventDefault();
            cancel();
        }
    };
    const box = `h-8 w-full min-w-28 rounded-md border bg-surface px-2 text-sm focus:ring-2 focus:outline-none ${
        error ? 'border-danger focus:ring-danger/60' : 'border-accent focus:ring-accent/70'
    } ${field.type === 'number' || field.type === 'money' ? 'text-end tabular-nums' : ''}`;

    return (
        <div className="relative" onClick={(e) => e.stopPropagation()}>
            {field.type === 'select' ? (
                <select
                    ref={input}
                    value={draft}
                    aria-label={column.label || field.label}
                    aria-invalid={!!error || undefined}
                    disabled={save.isPending}
                    onChange={(e) => setDraft(e.target.value)}
                    onBlur={commit}
                    onKeyDown={keys}
                    className={box}
                >
                    {!field.rules.required && <option value="">—</option>}
                    {field.options?.map((o) => (
                        <option key={String(o.value)} value={String(o.value)}>{o.label}</option>
                    ))}
                </select>
            ) : (
                <input
                    ref={input}
                    type={field.type === 'email' ? 'email' : 'text'}
                    inputMode={field.type === 'number' || field.type === 'money' ? 'decimal' : undefined}
                    value={draft}
                    aria-label={column.label || field.label}
                    aria-invalid={!!error || undefined}
                    readOnly={save.isPending}
                    onChange={(e) => setDraft(e.target.value)}
                    onBlur={commit}
                    onKeyDown={keys}
                    className={box}
                />
            )}
            {field.translatable && locales.length > 1 && (
                <span className="pointer-events-none absolute top-2 end-2 rounded bg-surface-sunken px-1 text-[10px] font-semibold tracking-wide text-ink-faint uppercase">{fallback}</span>
            )}
            {error && (
                <p role="alert" className="absolute top-full start-0 z-10 mt-1 rounded bg-danger px-2 py-1 text-xs whitespace-nowrap text-on-danger shadow">
                    {error}
                </p>
            )}
        </div>
    );
}
