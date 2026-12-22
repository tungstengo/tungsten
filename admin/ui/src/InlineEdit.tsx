// InlineEdit changes one value right in the table, for a column marked
// Editable. It saves through the same PATCH as the edit form, so the
// field's rules and the resource's Can decide, and shows the row's new
// value at once, rolling back if the server refuses.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Pencil } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';

import { ApiError, updateRecord, type ColumnSpec, type FieldSpec, type ListPage, type Row } from './api';
import { Cell } from './cells';
import { t } from './i18n';
import { amountText, toMinor } from './money';

// The form fields a cell edits; the server refuses other Editable columns
// at startup.
export const inlineTypes = ['text', 'email', 'number', 'money', 'select'];

export function InlineEdit({ path, slug, row, column, field, listKey, notify, label }: {
    path: string;
    slug: string;
    row: Row;
    column: ColumnSpec;
    field: FieldSpec;
    listKey: unknown[];
    notify: (message: string) => void;
    label?: string;
}) {
    const queries = useQueryClient();
    const id = useId();
    const value = row[column.name];
    const [editing, setEditing] = useState(false);
    const [draft, setDraft] = useState('');
    const [error, setError] = useState('');
    const input = useRef<HTMLInputElement & HTMLSelectElement>(null);

    const asText = (v: unknown) => (field.type === 'money' ? amountText(v, field.currency) : v === null || v === undefined ? '' : String(v));
    const parsed = (text: string): unknown => {
        if (field.type === 'money') return toMinor(text, field.currency);
        return text.trim() === '' ? null : text.trim();
    };

    useEffect(() => {
        if (editing) input.current?.focus();
        if (editing && input.current instanceof HTMLInputElement) input.current.select();
    }, [editing]);

    const save = useMutation({
        mutationFn: (next: unknown) => updateRecord(path, slug, String(row.id), { [column.name]: next }),
        onMutate: (next) => {
            const before = queries.getQueryData<ListPage>(listKey);
            queries.setQueryData<ListPage>(listKey, (page) =>
                page && { ...page, data: page.data.map((r) => (r.id === row.id ? { ...r, [column.name]: next } : r)) },
            );
            return { before };
        },
        onSuccess: () => setEditing(false),
        onError: (err, _next, ctx) => {
            if (ctx?.before) queries.setQueryData(listKey, ctx.before);
            const rule = err instanceof ApiError ? err.errors[column.name]?.[0] : undefined;
            if (rule) {
                // Keep the input open with what was typed, so it can be fixed.
                setError(t.rule(rule.rule, rule.value));
                return;
            }
            setEditing(false);
            notify(err instanceof ApiError && err.status === 403 && err.message ? err.message : t.toggleFailed);
        },
        onSettled: () => {
            queries.invalidateQueries({ queryKey: ['dashboard'] });
            queries.invalidateQueries({ queryKey: ['view', slug] });
            queries.invalidateQueries({ queryKey: ['activity'] });
        },
    });

    const commit = () => {
        if (save.isPending) return;
        const next = parsed(draft);
        if (String(next ?? '') === String(value ?? '')) {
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
                onClick={(e) => {
                    e.stopPropagation();
                    setDraft(asText(value));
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
            {error && (
                <p role="alert" className="absolute top-full start-0 z-10 mt-1 rounded bg-danger px-2 py-1 text-xs whitespace-nowrap text-on-danger shadow">
                    {error}
                </p>
            )}
        </div>
    );
}
