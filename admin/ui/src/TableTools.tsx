// The table's toolbar tools: the column picker, the page size and the CSV
// download, plus the switch a Toggle column shows in each row. Column and
// page-size choices are the user's own, kept in localStorage per resource.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Columns3, Download } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import { updateRecord, type ColumnSpec, type ListPage, type Row } from './api';
import { t } from './i18n';

export function usePref<T>(key: string, fallback: T): [T, (v: T) => void] {
    const [value, setValue] = useState<T>(() => {
        try {
            const raw = localStorage.getItem(key);
            return raw === null ? fallback : (JSON.parse(raw) as T);
        } catch {
            return fallback;
        }
    });
    return [
        value,
        (v: T) => {
            setValue(v);
            try {
                localStorage.setItem(key, JSON.stringify(v));
            } catch {
                // Private mode or full storage: the choice lasts this visit only.
            }
        },
    ];
}

export const pageSizes = [10, 25, 50, 100];

export function ColumnPicker({ columns, hidden, onChange }: { columns: ColumnSpec[]; hidden: string[]; onChange: (hidden: string[]) => void }) {
    const [open, setOpen] = useState(false);
    const root = useRef<HTMLDivElement>(null);

    useEffect(() => {
        if (!open) return;
        const close = (e: MouseEvent) => {
            if (!root.current?.contains(e.target as Node)) setOpen(false);
        };
        const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
        document.addEventListener('mousedown', close);
        document.addEventListener('keydown', esc);
        return () => {
            document.removeEventListener('mousedown', close);
            document.removeEventListener('keydown', esc);
        };
    }, [open]);

    const named = columns.filter((c) => c.label || c.type === 'image');
    const shown = named.filter((c) => !hidden.includes(c.name)).length;

    return (
        <div ref={root} className="relative">
            <button
                type="button"
                aria-expanded={open}
                onClick={() => setOpen(!open)}
                className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line-strong bg-surface px-2.5 text-[13px] text-ink-muted hover:bg-surface-sunken hover:text-ink"
            >
                <Columns3 className="size-3.5" />
                {t.columns}
                {shown < named.length && <span className="tabular-nums text-ink-faint">{shown}/{named.length}</span>}
            </button>
            {open && (
                <div className="absolute end-0 z-20 mt-1 w-56 rounded-md border border-line bg-surface p-1 shadow-pop animate-pop max-sm:fixed max-sm:inset-x-3 max-sm:top-auto max-sm:end-3 max-sm:bottom-3 max-sm:w-auto">
                    <p className="px-2 pt-1.5 pb-1 text-xs font-medium text-ink-faint">{t.showColumns}</p>
                    {named.map((c) => {
                        const on = !hidden.includes(c.name);
                        return (
                            <label key={c.name} className="flex h-8 cursor-pointer items-center gap-2.5 rounded px-2 text-sm hover:bg-surface-sunken">
                                <input
                                    type="checkbox"
                                    checked={on}
                                    // Keep at least one column, or the table has nothing to click.
                                    disabled={on && shown === 1}
                                    onChange={() => onChange(on ? [...hidden, c.name] : hidden.filter((n) => n !== c.name))}
                                    className="size-4 rounded border-line-strong accent-accent"
                                />
                                {c.label || c.name}
                            </label>
                        );
                    })}
                    <div className="mt-1 border-t border-line pt-1">
                        <button
                            type="button"
                            onClick={() => onChange(columns.filter((c) => c.hidden).map((c) => c.name))}
                            className="h-8 w-full rounded px-2 text-start text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink"
                        >
                            {t.resetColumns}
                        </button>
                    </div>
                </div>
            )}
        </div>
    );
}

// ExportLink downloads the list as it is filtered and sorted, as CSV or as
// an Excel workbook (numbers, amounts and dates typed, the header frozen).
export function ExportLink({ href }: { href: string }) {
    const link = 'inline-flex h-full items-center px-2.5 hover:bg-surface-sunken hover:text-ink focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none';
    return (
        <span role="group" aria-label={t.export} className="inline-flex h-8 items-stretch overflow-hidden rounded-md border border-line-strong bg-surface text-[13px] text-ink-muted">
            <span className="inline-flex items-center gap-1.5 border-e border-line pe-2 ps-2.5">
                <Download className="size-3.5" aria-hidden />
                {t.export}
            </span>
            <a href={href} download className={link} aria-label={t.exportAs('CSV')}>CSV</a>
            <a href={`${href}&format=xlsx`} download className={`${link} border-s border-line`} aria-label={t.exportAs('Excel')}>Excel</a>
        </span>
    );
}

export function PageSize({ value, onChange }: { value: number; onChange: (n: number) => void }) {
    return (
        <label className="flex items-center gap-2 max-sm:hidden">
            <span>{t.perPage}</span>
            <select
                value={value}
                onChange={(e) => onChange(Number(e.target.value))}
                className="h-8 rounded-md border border-line-strong bg-surface px-2 text-sm text-ink tabular-nums"
            >
                {pageSizes.map((n) => <option key={n} value={n}>{n}</option>)}
            </select>
        </label>
    );
}

// InlineToggle flips a boolean from the table. It updates the row at once
// and rolls back if the server refuses.
export function InlineToggle({ path, slug, row, column, listKey, notify }: {
    path: string;
    slug: string;
    row: Row;
    column: ColumnSpec;
    listKey: unknown[];
    notify: (message: string) => void;
}) {
    const queries = useQueryClient();
    const on = row[column.name] === true;
    const save = useMutation({
        mutationFn: (next: boolean) => updateRecord(path, slug, String(row.id), { [column.name]: next }),
        onMutate: (next) => {
            const before = queries.getQueryData<ListPage>(listKey);
            queries.setQueryData<ListPage>(listKey, (page) =>
                page && { ...page, data: page.data.map((r) => (r.id === row.id ? { ...r, [column.name]: next } : r)) },
            );
            return { before };
        },
        onError: (_e, _next, ctx) => {
            if (ctx?.before) queries.setQueryData(listKey, ctx.before);
            notify(t.toggleFailed);
        },
        onSettled: () => {
            queries.invalidateQueries({ queryKey: ['dashboard'] });
            queries.invalidateQueries({ queryKey: ['view', slug] });
            queries.invalidateQueries({ queryKey: ['activity'] });
        },
    });

    return (
        <button
            type="button"
            role="switch"
            aria-checked={on}
            aria-label={column.label}
            disabled={save.isPending}
            onClick={(e) => {
                e.stopPropagation();
                save.mutate(!on);
            }}
            className="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full align-middle transition-colors disabled:opacity-70"
            style={{ background: on ? 'var(--color-accent)' : 'var(--color-line-strong)' }}
        >
            <span className={`absolute start-0.5 size-4 rounded-full bg-white shadow-sm transition-transform ${on ? 'translate-x-4 rtl:-translate-x-4' : ''}`} />
        </button>
    );
}
