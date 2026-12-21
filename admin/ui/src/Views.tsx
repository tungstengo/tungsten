// Saved views: a user's own named lists (filters, tab, search and sort),
// shown as tabs after the resource's own, with a button to save the list
// as it is now.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Bookmark, BookmarkPlus, LoaderCircle, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import { ApiError, deleteView, fetchViews, saveView } from './api';
import { t } from './i18n';

// viewQuery keeps a list URL's view parameters, sorted, as the server
// stores them, so a saved view can be recognised as the current one.
export function viewQuery(search: URLSearchParams): string {
    const out = new URLSearchParams();
    for (const key of [...new Set(search.keys())].sort()) {
        const v = search.get(key)?.trim();
        if (v && (key === 'tab' || key === 'sort' || key === 'search' || key.startsWith('filter['))) out.set(key, v);
    }
    return out.toString();
}

export const sameQuery = (a: string, b: string) => viewQuery(new URLSearchParams(a)) === viewQuery(new URLSearchParams(b));

export function SavedViewTabs({ path, slug, url, navigate, notify }: {
    path: string;
    slug: string;
    url: URL;
    navigate: (to: string) => void;
    notify: (msg: string) => void;
}) {
    const queries = useQueryClient();
    const views = useQuery({ queryKey: ['views', slug], queryFn: () => fetchViews(path, slug) });
    const remove = useMutation({
        mutationFn: (id: number) => deleteView(path, id),
        onSuccess: () => queries.invalidateQueries({ queryKey: ['views', slug] }),
    });
    const [naming, setNaming] = useState(false);
    const current = viewQuery(url.searchParams);
    const listURL = `${path}/r/${slug}`;
    const active = views.data?.data.find((v) => sameQuery(v.query, current));
    // A tab alone is already a tab; a view needs a filter, search or sort.
    const savable = [...new URLSearchParams(current).keys()].some((k) => k !== 'tab');

    return (
        <>
            {views.data?.data.map((v) => {
                const on = v === active;
                return (
                    <span key={v.id} className={`-mb-px inline-flex h-9 shrink-0 items-center border-b-2 ${on ? 'border-ink' : 'border-transparent'}`}>
                        <button
                            type="button"
                            aria-current={on ? 'page' : undefined}
                            onClick={() => navigate(`${listURL}?${v.query}`)}
                            className={`inline-flex items-center gap-1.5 px-2.5 text-sm whitespace-nowrap ${on ? 'font-medium text-ink' : 'text-ink-muted hover:text-ink'}`}
                        >
                            <Bookmark className="size-3.5 text-ink-faint" />
                            {v.name}
                        </button>
                        {on && (
                            <button type="button" aria-label={t.deleteView(v.name)} onClick={() => remove.mutate(v.id)} className="-ms-1 me-1 grid size-5 place-items-center rounded text-ink-faint hover:bg-surface-sunken hover:text-danger">
                                <X className="size-3.5" />
                            </button>
                        )}
                    </span>
                );
            })}
            {savable && !active && (
                <button
                    type="button"
                    onClick={() => setNaming(true)}
                    className="-mb-px inline-flex h-9 shrink-0 items-center gap-1.5 border-b-2 border-transparent px-2.5 text-sm whitespace-nowrap text-accent hover:text-ink"
                >
                    <BookmarkPlus className="size-4" />
                    {t.saveView}
                </button>
            )}
            {naming && (
                <NameDialog
                    onClose={() => setNaming(false)}
                    onSave={async (name) => {
                        await saveView(path, { resource: slug, name, query: current });
                        await queries.invalidateQueries({ queryKey: ['views', slug] });
                        notify(t.viewSaved);
                        setNaming(false);
                    }}
                />
            )}
        </>
    );
}

function NameDialog({ onClose, onSave }: { onClose: () => void; onSave: (name: string) => Promise<void> }) {
    const ref = useRef<HTMLDialogElement>(null);
    const [name, setName] = useState('');
    const [error, setError] = useState<string>();
    const [busy, setBusy] = useState(false);
    useEffect(() => ref.current?.showModal(), []);

    return (
        <dialog
            ref={ref}
            aria-label={t.saveView}
            onCancel={(e) => { e.preventDefault(); onClose(); }}
            className="m-auto w-[min(22rem,calc(100%-2rem))] rounded-lg border border-line bg-surface p-0 text-ink shadow-pop animate-pop"
        >
            <form
                className="flex flex-col gap-3 p-5"
                onSubmit={async (e) => {
                    e.preventDefault();
                    setBusy(true);
                    try {
                        await onSave(name);
                    } catch (err) {
                        const first = err instanceof ApiError ? Object.values(err.errors)[0]?.[0] : undefined;
                        setError(first ? t.rule(first.rule, first.value) : (err as Error).message);
                    } finally {
                        setBusy(false);
                    }
                }}
            >
                <label className="flex flex-col gap-1.5 text-sm font-medium">
                    {t.viewName}
                    <input
                        autoFocus
                        value={name}
                        maxLength={40}
                        onChange={(e) => setName(e.target.value)}
                        className="h-9 rounded-md border border-line-strong bg-surface px-3 text-sm font-normal focus:border-accent focus:ring-2 focus:ring-accent/70 focus:outline-none"
                    />
                </label>
                {error && <p role="alert" className="text-sm text-danger">{error}</p>}
                <div className="flex justify-end gap-2">
                    <button type="button" onClick={onClose} className="h-9 rounded-md px-3 text-sm text-ink-muted hover:bg-surface-sunken">{t.cancel}</button>
                    <button type="submit" disabled={busy || !name.trim()} className="inline-flex h-9 items-center gap-2 rounded-md bg-ink px-3.5 text-sm font-medium text-canvas disabled:opacity-40">
                        {busy && <LoaderCircle className="size-4 animate-spin" />}
                        {t.saveView}
                    </button>
                </div>
            </form>
        </dialog>
    );
}
