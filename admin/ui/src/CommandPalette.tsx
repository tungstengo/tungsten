// The command palette (Ctrl+K / ⌘K): jump to any page, start a new record,
// or find a record of any resource by name. Arrow keys move, Enter opens.
// It follows the dialog and combobox patterns of the WAI-ARIA practices:
// focus stays on its input while it is open (the list's active option is
// named by aria-activedescendant) and goes back where it was when it closes.

import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { CornerDownLeft, LayoutDashboard, LoaderCircle, Plus, Search } from 'lucide-react';
import { useEffect, useId, useMemo, useRef, useState } from 'react';

import { fetchSearch, type ResourceSchema } from './api';
import { t } from './i18n';
import { iconFor } from './icons';
import { finder } from './letters';
import { listed } from './listed';

interface Item {
    key: string;
    label: string;
    hint?: string;
    href: string;
    icon?: React.ReactNode;
    image?: string;
}

interface Section {
    title: string;
    items: Item[];
    more?: { label: string; href: string };
}

export function CommandPalette({ open, onClose, path, resources, navigate }: {
    open: boolean;
    onClose: () => void;
    path: string;
    resources: ResourceSchema[];
    navigate: (to: string) => void;
}) {
    const [query, setQuery] = useState('');
    const [debounced, setDebounced] = useState('');
    // The key of the option the user moved to, not its place: records arrive
    // above the pages while the user is already choosing.
    const [picked, setPicked] = useState<string | null>(null);
    // Enter pressed before the records of what was typed are there waits for
    // them: until then the first one is a hit of the search before.
    const [enterPending, setEnterPending] = useState<{ newTab: boolean } | null>(null);
    const input = useRef<HTMLInputElement>(null);
    const listRef = useRef<HTMLDivElement>(null);
    const ids = useId();
    const optionID = (i: number) => `${ids}-option-${i}`;

    useEffect(() => {
        if (!open) return;
        setQuery('');
        setDebounced('');
        setPicked(null);
        setEnterPending(null);
        // Focus goes back to where it was, unless closing moved it on.
        const before = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        requestAnimationFrame(() => input.current?.focus());
        return () => {
            if (before?.isConnected && (document.activeElement === document.body || document.activeElement === null)) before.focus();
        };
    }, [open]);
    useEffect(() => {
        const id = setTimeout(() => setDebounced(query.trim()), 150);
        return () => clearTimeout(id);
    }, [query]);

    const search = useQuery({
        queryKey: ['search', debounced],
        queryFn: () => fetchSearch(path, debounced),
        enabled: open && debounced.length >= 2,
        placeholderData: keepPreviousData,
        staleTime: 10_000,
    });

    const sections = useMemo<Section[]>(() => {
        const match = finder(query);
        const pages: Item[] = [
            { key: 'home', label: t.dashboard, href: path || '/', icon: <LayoutDashboard className="size-4" /> },
            ...listed(resources).map((r) => {
                const Icon = iconFor(r.icon);
                return { key: `r:${r.slug}`, label: r.label, hint: r.group, href: `${path}/r/${r.slug}`, icon: <Icon className="size-4" /> };
            }),
        ].filter((i) => match(i.label));
        const creates: Item[] = listed(resources)
            .filter((r) => r.form.length > 0 && r.can.create)
            .map((r) => ({ key: `new:${r.slug}`, label: r.singular ? t.create(r.singular) : `${t.newRecord}: ${r.label}`, href: `${path}/r/${r.slug}/create`, icon: <Plus className="size-4" /> }))
            .filter((i) => match(i.label));

        const out: Section[] = [];
        // Records first once the user types: that is what a search is for.
        if (debounced.length >= 2) {
            for (const g of search.data?.groups ?? []) {
                const r = resources.find((x) => x.slug === g.slug);
                if (!r) continue;
                // A record without a picture of its own shows its resource's icon.
                const Icon = iconFor(r.icon);
                out.push({
                    title: r.label,
                    items: g.hits.map((h) => ({ key: `h:${g.slug}:${h.id}`, label: h.title, hint: h.subtitle, image: h.image, icon: <Icon className="size-4" />, href: `${path}/r/${g.slug}/${h.id}` })),
                    more: g.total > g.hits.length ? { label: t.allResults(g.total), href: `${path}/r/${g.slug}?search=${encodeURIComponent(debounced)}` } : undefined,
                });
            }
        }
        if (pages.length) out.push({ title: t.pages, items: pages });
        if (creates.length) out.push({ title: t.actionsTitle, items: creates });
        return out;
    }, [query, debounced, search.data, resources, path]);

    const flat = sections.flatMap((s) => [...s.items, ...(s.more ? [{ key: `more:${s.title}`, label: s.more.label, href: s.more.href }] : [])]);
    const active = Math.max(0, flat.findIndex((item) => item.key === picked));
    const pick = (i: number) => setPicked(flat[Math.max(0, Math.min(i, flat.length - 1))]?.key ?? null);
    useEffect(() => {
        listRef.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
    }, [active]);

    const caughtUp = debounced === query.trim() && (debounced.length < 2 || !search.isFetching);
    const latest = useRef<(newTab: boolean) => void>(() => {});
    useEffect(() => {
        if (!enterPending || !caughtUp) return;
        setEnterPending(null);
        latest.current(enterPending.newTab);
    }, [enterPending, caughtUp]);

    if (!open) return null;

    const go = (item?: Item, newTab = false) => {
        if (!item) return;
        if (newTab) {
            window.open(item.href, '_blank', 'noopener');
            return;
        }
        onClose();
        navigate(item.href);
    };
    latest.current = (newTab) => go(flat[active], newTab);
    const onKey = (e: React.KeyboardEvent) => {
        if (e.key === 'ArrowDown') {
            e.preventDefault();
            pick(active + 1);
        } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            pick(active - 1);
        } else if (e.key === 'Home' && flat.length) {
            e.preventDefault();
            pick(0);
        } else if (e.key === 'End' && flat.length) {
            e.preventDefault();
            pick(flat.length - 1);
        } else if (e.key === 'Enter') {
            e.preventDefault();
            const newTab = e.metaKey || e.ctrlKey;
            // One the arrows went to is the one meant, whatever comes after.
            if (caughtUp || flat[active]?.key === picked) go(flat[active], newTab);
            else setEnterPending({ newTab });
        } else if (e.key === 'Escape') {
            e.preventDefault();
            onClose();
        } else if (e.key === 'Tab') {
            // The input is the dialog's only stop: Tab stays in it.
            e.preventDefault();
        }
    };

    const failed = search.isError && debounced.length >= 2 && !search.isFetching;
    let index = -1;
    const row = (item: Item, more = false) => {
        index++;
        const i = index;
        const on = i === active;
        // The option itself is what a click chooses; Ctrl/⌘ or a middle click
        // opens it in a new tab, as a link would.
        return (
            <li
                key={item.key}
                id={optionID(i)}
                role="option"
                aria-selected={on}
                data-active={on}
                onMouseMove={() => setPicked(item.key)}
                onMouseDown={(e) => e.preventDefault()}
                onClick={(e) => go(item, e.metaKey || e.ctrlKey || e.shiftKey)}
                onAuxClick={(e) => {
                    if (e.button === 1) go(item, true);
                }}
                className={`flex h-10 cursor-pointer items-center gap-3 rounded-md px-3 text-sm ${on ? 'bg-surface-sunken text-ink' : 'text-ink-muted'} ${more ? 'text-[13px]' : ''}`}
            >
                {item.image ? (
                    <img src={item.image} alt="" className="size-6 shrink-0 rounded border border-line object-cover" />
                ) : item.icon ? (
                    <span className="grid size-6 shrink-0 place-items-center text-ink-faint">{item.icon}</span>
                ) : (
                    <span className="size-6 shrink-0" />
                )}
                <span className={`truncate ${more ? '' : 'font-medium text-ink'}`}>{item.label}</span>
                {item.hint && <span className="truncate text-ink-faint">{item.hint}</span>}
                {on && <CornerDownLeft className="ms-auto size-3.5 shrink-0 text-ink-faint" />}
            </li>
        );
    };

    return (
        <div className="fixed inset-0 z-40 flex items-start justify-center bg-black/40 px-4 pt-[12vh]" onMouseDown={onClose}>
            <div
                role="dialog"
                aria-modal="true"
                aria-label={t.searchEverything}
                onMouseDown={(e) => e.stopPropagation()}
                className="w-full max-w-xl overflow-hidden adm-card rounded-xl border border-line bg-surface shadow-pop animate-pop"
            >
                <div className="flex items-center gap-3 border-b border-line px-4">
                    {search.isFetching ? <LoaderCircle className="size-4 animate-spin text-ink-faint" /> : <Search className="size-4 text-ink-faint" />}
                    <input
                        ref={input}
                        value={query}
                        onChange={(e) => {
                            setQuery(e.target.value);
                            setPicked(null);
                            setEnterPending(null);
                        }}
                        onKeyDown={onKey}
                        role="combobox"
                        aria-label={t.searchEverything}
                        aria-expanded="true"
                        aria-autocomplete="list"
                        aria-controls={`${ids}-list`}
                        aria-activedescendant={flat.length ? optionID(active) : undefined}
                        placeholder={t.searchEverything}
                        className="h-12 flex-1 bg-transparent text-[15px] placeholder:text-ink-faint focus:outline-none"
                    />
                    <kbd className="rounded border border-line px-1.5 py-0.5 text-[11px] text-ink-faint">Esc</kbd>
                </div>
                <div ref={listRef} id={`${ids}-list`} role="listbox" aria-label={t.searchEverything} className="max-h-[55vh] overflow-y-auto p-2">
                    {sections.map((s, si) => (
                        <div key={s.title} role="group" aria-labelledby={`${ids}-group-${si}`} className="mb-1">
                            <p id={`${ids}-group-${si}`} className="px-3 pt-2 pb-1 text-xs font-medium text-ink-faint">{s.title}</p>
                            <ul role="none">
                                {s.items.map((item) => row(item))}
                                {s.more && row({ key: `more:${s.title}`, label: s.more.label, href: s.more.href }, true)}
                            </ul>
                        </div>
                    ))}
                    {failed && <p role="alert" className="px-3 py-4 text-center text-sm text-danger">{search.error.message}</p>}
                    {flat.length === 0 && !search.isFetching && !failed && (
                        <p className="px-3 py-8 text-center text-sm text-ink-muted">{t.noMatches(query.trim())}</p>
                    )}
                </div>
            </div>
        </div>
    );
}

// useHotkey opens the palette on Ctrl+K / ⌘K anywhere, and on "/" when the
// user is not typing in a field.
export function usePaletteHotkey(open: () => void) {
    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            const typing = e.target instanceof HTMLElement && (e.target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(e.target.tagName));
            if ((e.key === 'k' || e.key === 'K') && (e.metaKey || e.ctrlKey)) {
                e.preventDefault();
                open();
            } else if (e.key === '/' && !typing && !e.metaKey && !e.ctrlKey && !e.altKey) {
                e.preventDefault();
                open();
            }
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    }, [open]);
}
