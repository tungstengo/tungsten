import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowDown, ArrowUp, ChevronLeft, ChevronRight, ChevronsUpDown, LoaderCircle, Plus, Search } from 'lucide-react';
import { Fragment, useEffect, useRef, useState } from 'react';

import { available, RowMenu, SelectionBar, useActionRunner } from './Actions';
import { ErrorState } from './App';
import { ImportButton } from './Import';
import { Hint } from './Hint';
import { InlineEdit, inlineTypes } from './InlineEdit';
import { PageTitle } from './PageTitle';
import { SavedViewTabs, sameQuery, viewQuery } from './Views';
import { exportURL, fetchCounts, fetchList, fetchViews, takePrimedList, type ColumnSpec, type ResourceSchema, type Row } from './api';
import { FilterBar } from './Filters';
import { useLocalListState, useURLListState } from './listState';
import { Cell } from './cells';
import { formatMoney } from './money';
import { formatTotal } from './numbers';
import { locale, t } from './i18n';
import { ColumnPicker, ExportLink, InlineToggle, PageSize, usePref } from './TableTools';
import { parentParam, type ParentRef } from './parent';
import { openedFromHere } from './router';
import { RelatedForm } from './RelatedForm';

interface Props {
    path: string;
    resource: ResourceSchema;
    url: URL;
    navigate: (to: string, replace?: boolean) => void;
    notify: (message: string, failed?: boolean) => void;
    // parent embeds the list on a parent record's detail page, showing only
    // the rows whose foreign key holds the parent's id.
    parent?: ParentRef & { label: string };
    // savedViews shows the user's saved views beside the tabs.
    savedViews?: boolean;
}

const countFormat = new Intl.NumberFormat(locale);

export function ResourceList({ path, resource, url, navigate, notify, parent, savedViews }: Props) {
    const listURL = `${path}/r/${resource.slug}`;
    const urlState = useURLListState(url, navigate, listURL);
    const localState = useLocalListState();
    const state = parent ? localState : urlState;
    // Inside a parent the foreign key is the same on every row, so its column and filter only add noise.
    const allColumns = parent ? resource.table.filter((c) => c.name !== parent.foreignKey) : resource.table;
    const [hidden, setHidden] = usePref<string[]>(`admin:${resource.slug}:hidden`, resource.table.filter((c) => c.hidden).map((c) => c.name));
    const columns = allColumns.filter((c) => !hidden.includes(c.name));
    const [perPage, setPerPage] = usePref(`admin:${resource.slug}:perPage`, parent ? 10 : 25);
    const filterSpecs = parent ? resource.filters.filter((f) => f.name !== parent.foreignKey) : resource.filters;
    const { page, sort, search, filters } = state;
    const tabs = parent ? [] : (resource.tabs ?? []);
    const tab = tabs.some((x) => x.name === state.tab) ? state.tab : '';
    // The trash is its own view of the list: same table, only trashed rows.
    const trashed = resource.can.trash && !parent && state.trashed;
    const setParams = state.set;
    const setFilters = state.setFilters;

    // The box takes a search that came from elsewhere (Back, a saved view).
    // Its own search coming back is left alone: by then the user may have
    // typed on, and the trimmed text would take a letter or a space away.
    const [draft, setDraft] = useState(search);
    const sent = useRef(search);
    useEffect(() => {
        if (search === sent.current) return;
        sent.current = search;
        setDraft(search);
    }, [search]);

    // Debounce typing into the search box.
    useEffect(() => {
        const term = draft.trim();
        if (term === search) return;
        const id = setTimeout(() => {
            sent.current = term;
            setParams({ search: term, page: 1 }, true);
        }, 250);
        return () => clearTimeout(id);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [draft]);

    const filterKey = JSON.stringify(Object.entries(filters).filter(([k]) => !k.endsWith('.label')));

    const queries = useQueryClient();
    const listKey = ['list', resource.slug, page, perPage, trashed, tab, sort, search, filterKey, parent?.slug, parent?.id, parent?.foreignKey];
    const list = useQuery({
        queryKey: listKey,
        queryFn: () => fetchList(path, resource.slug, { page, perPage, trashed, tab, sort, search, filters, parent }),
        // The page may have brought this answer along; then there is no wait.
        initialData: () => takePrimedList(resource.slug, { page, perPage, trashed, tab, sort, search, filters, parent }),
        placeholderData: keepPreviousData,
    });
    // Back from a record puts the focus on its row again. The rows of before
    // are there at once, but a change to a record may have taken it off the
    // list: then the focus waits for the new answer.
    const [opened] = useState(() => (parent ? '' : openedFromHere()));
    const wasOpened = (id: Row['id']) => opened === `${listURL}/${id}` || opened === `${listURL}/${id}/edit`;
    const openedRow = useRef<HTMLAnchorElement>(null);
    const outdated = list.isFetching && queries.getQueryState(listKey)?.isInvalidated;
    const settled = !opened || list.isError || (!!list.data && !outdated);
    const activeSort = list.data?.sort ?? sort;
    const toggleSort = (column: ColumnSpec) => {
        // After Z to A comes the list's own order, unless that is the same one.
        const unsorted = resource.default_sort === `-${column.name}` ? column.name : '';
        const next = activeSort === column.name ? `-${column.name}` : activeSort === `-${column.name}` ? unsorted : column.name;
        setParams({ sort: next, page: 1 });
    };

    const editable = resource.form.length > 0 && resource.can.update;
    const creatable = resource.form.length > 0 && resource.can.create;
    const allowed = resource.actions.filter((a) =>
        a.name === 'delete' ? resource.can.delete : a.name === 'restore' ? resource.can.restore : a.name === 'force_delete' ? resource.can.force_delete : !a.denied)
        .filter((a) => !!a.trash === trashed);
    const counts = useQuery({
        queryKey: ['list', resource.slug, 'counts'],
        queryFn: () => fetchCounts(path, resource.slug),
        enabled: (resource.can.trash || tabs.length > 0) && !parent,
    });
    // A saved view that matches the URL is the active tab, not the tab under it.
    const saved = useQuery({ queryKey: ['views', resource.slug], queryFn: () => fetchViews(path, resource.slug), enabled: !!savedViews && !parent });
    const viewOn = !!saved.data?.data.some((v) => sameQuery(v.query, viewQuery(url.searchParams)));
    // The tab bar: All, each Tab, then the trash; each with its count.
    const views = [
        { key: '', label: tabs.length ? t.allTab : t.records_tab, count: tabs.length ? counts.data?.all : undefined, on: !trashed && !viewOn && tab === '', go: { trashed: false, tab: '', page: 1 } },
        ...tabs.map((x) => ({ key: x.name, label: x.label, count: counts.data?.tabs[x.name], on: !trashed && !viewOn && tab === x.name, go: { trashed: false, tab: x.name, page: 1 } })),
        ...(resource.can.trash ? [{ key: '#trash', label: t.trash, count: counts.data?.trash || undefined, on: trashed, go: { trashed: true, tab: '', page: 1 } }] : []),
    ];
    // With nothing but the list itself to choose (no tab, trash or saved
    // view), there is no tab bar: "Save view" sits with the list's tools.
    const loneTab = views.length === 1 && !saved.data?.data.length;
    const go = (to: string) => (e: React.MouseEvent) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        e.preventDefault();
        e.stopPropagation();
        navigate(to);
    };
    // A click anywhere on a row opens it, unless the user is selecting text.
    const openRow = (id: Row['id']) => (e: React.MouseEvent) => {
        // A modified click on a link in the row opens a tab of its own.
        if (e.metaKey || e.ctrlKey || e.shiftKey) return;
        if (trashed || window.getSelection()?.toString()) return;
        navigate(`${listURL}/${id}`);
    };

    // On a parent's page, New and Edit open the form over the page (a
    // relation manager); a modified click still opens the full page.
    const [related, setRelated] = useState<{ id?: string } | null>(null);
    const inDialog = (target: { id?: string }, href: string) => (e: React.MouseEvent) => {
        if (!parent) return go(href)(e);
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        e.preventDefault();
        e.stopPropagation();
        setRelated(target);
    };

    const data = list.data;
    // The page may be gone: its last records were deleted, or the link is an
    // old one. The list then shows the last page it has. One page back at
    // least, as the count may be a few seconds old.
    const pastEnd = !!data && !list.isPlaceholderData && data.data.length === 0 && data.total > 0 && page > 1;
    const lastPage = data?.last_page ?? 1;
    useEffect(() => {
        if (pastEnd) setParams({ page: Math.min(lastPage, page - 1) }, true);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [pastEnd, lastPage, page]);
    // From a parent's detail page, "New" starts with the parent picked and
    // returns there after saving.
    const newURL = parent
        ? `${listURL}/create?${encodeURIComponent(parent.foreignKey)}=${encodeURIComponent(parent.id)}&_parent=${encodeURIComponent(parentParam(parent))}&back=${encodeURIComponent(window.location.pathname)}`
        : `${listURL}/create`;
    // The row link sits on the first column that names the record, not on a thumbnail.
    const linkColumn = Math.max(0, columns.findIndex((c) => c.type !== 'image'));

    // Selection covers rows on the current page and clears when the list changes.
    const [selected, setSelected] = useState<Set<Row['id']>>(new Set());
    useEffect(() => setSelected(new Set()), [resource.slug, page, perPage, sort, search, filterKey, trashed, tab]);
    const pageIds = data?.data.map((r) => r.id) ?? [];
    // Until another page's rows arrive, those of before are on the screen. One
    // of them ticked would stay selected, out of sight, under the new rows, and
    // a switch or a cell would save a change that the row does not show.
    const outgoing = list.isPlaceholderData;
    const toggle = (id: Row['id'], on: boolean) => {
        const next = new Set(selected);
        if (on) next.add(id);
        else next.delete(id);
        setSelected(next);
    };
    const selectable = allowed.some((a) => a.bulk);
    const hasMenu = (editable && !trashed) || allowed.some((a) => a.row || a.name === 'delete');
    const actions = useActionRunner(path, resource, notify, () => setSelected(new Set()));

    // A link such as ?action=book&action.arrival=2027-01-02 opens a header
    // action's form with those values in it. It never runs one: an action
    // without a form is left alone, and the form waits for its button. The
    // address is cleaned at once, so that a reload does not ask again.
    const linked = parent ? null : url.searchParams.get('action');
    useEffect(() => {
        if (!linked) return;
        const given: Record<string, string> = {};
        const clean = new URL(url);
        for (const [name, value] of url.searchParams) {
            if (name.startsWith('action.')) given[name.slice(7)] = value;
            if (name === 'action' || name.startsWith('action.')) clean.searchParams.delete(name);
        }
        const action = resource.actions.find((a) => a.name === linked && a.header && !a.denied && !a.trash && a.form?.length);
        navigate(clean.pathname + clean.search, true);
        if (action) actions.start(action, [], given);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [linked]);

    // A Toggle column is a switch only when the form can write that field.
    const inlineField = (c: ColumnSpec) =>
        c.editable && editable ? resource.form.find((f) => f.name === c.name && inlineTypes.includes(f.type) && !f.read_only) : undefined;
    const toggleable = (c: ColumnSpec) => editable && resource.form.some((f) => f.name === c.name && f.type === 'toggle');
    const relationLabel = (c: ColumnSpec, row: Row) =>
        (c.type === 'relation' || c.type === 'image') && row[c.name] != null ? data?.labels?.[c.name]?.[String(row[c.name])] : undefined;
    // What a row is called, for the controls that every row has.
    const rowName = (row: Row) => {
        const c = columns[linkColumn];
        const name = c && (relationLabel(c, row) ?? row[c.name]);
        return typeof name === 'string' && name !== '' ? name : `#${row.id}`;
    };
    const filtered = Object.keys(filters).length > 0;
    const from = data && data.total > 0 ? (data.current_page - 1) * data.per_page + 1 : 0;
    const to = data ? from + data.data.length - 1 : 0;

    return (
        // The list scrolls in what the lines above it leave of the window; where
        // that is less than a few rows, a phone on its side or a page zoomed in,
        // the page scrolls.
        <div className={parent ? '' : 'flex min-h-0 flex-1 flex-col overflow-y-auto *:shrink-0'}>
            <header className={`flex flex-wrap items-end justify-between gap-4 ${parent ? 'pb-3' : 'px-8 pt-8 pb-5 max-md:px-4 max-md:pt-5'}`}>
                <div>
                    {parent ? (
                        <h2 className="text-base font-semibold">{parent.label}</h2>
                    ) : (
                        <PageTitle ready={settled} row={openedRow}>{resource.label}</PageTitle>
                    )}
                    {/* Read out as a search or a filter changes it; a list on a record's page only once it is searched. */}
                    <p role={parent && !search ? undefined : 'status'} className="mt-0.5 text-sm text-ink-muted tabular-nums">{data ? t.records(data.total) : ' '}</p>
                </div>
                <div className="flex items-center gap-2 max-md:w-full max-md:flex-wrap">
                {resource.searchable && (
                    <label className="relative block w-72 max-md:w-full max-md:basis-full">
                        <span className="sr-only">{t.search}</span>
                        <Search className="pointer-events-none absolute top-1/2 start-3 size-4 -translate-y-1/2 text-ink-faint" />
                        <input
                            type="search"
                            value={draft}
                            onChange={(e) => setDraft(e.target.value)}
                            placeholder={t.searchPlaceholder}
                            className="h-9 w-full rounded-md border border-line-strong bg-surface pe-3 ps-9 text-sm placeholder:text-ink-faint focus:border-accent focus:ring-2 focus:ring-accent/70 focus:outline-none"
                        />
                    </label>
                )}
                {!trashed && !parent && resource.actions.filter((a) => a.header && !a.denied).map((a) => (
                    <button
                        key={a.name}
                        type="button"
                        disabled={actions.busy}
                        onClick={() => actions.start(a, [])}
                        className={`inline-flex h-9 shrink-0 items-center rounded-md border bg-surface px-3 text-sm font-medium shadow-card transition-colors disabled:opacity-60 ${
                            a.destructive ? 'border-danger/40 text-danger hover:bg-danger-soft' : 'border-line-strong hover:bg-surface-sunken'
                        }`}
                    >
                        {a.label}
                    </button>
                ))}
                {creatable && !trashed && (
                    <a
                        href={newURL}
                        onClick={inDialog({}, newURL)}
                        className="inline-flex h-9 shrink-0 items-center gap-1.5 rounded-md bg-ink px-3.5 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90"
                    >
                        <Plus className="size-4" />
                        {resource.singular ? t.create(resource.singular) : t.newRecord}
                    </a>
                )}
                </div>
            </header>

            {(views.length > 1 || (savedViews && !loneTab)) && !parent && (
                <nav aria-label={t.views} className="relative -mt-1 mb-4 flex gap-1 overflow-x-auto border-b border-line px-8 [scrollbar-width:none] max-md:px-4">
                    {views.map((v) => (
                        <Fragment key={v.key}>
                        {v.key === '#trash' && savedViews && <SavedViewTabs path={path} slug={resource.slug} url={url} navigate={navigate} notify={notify} />}
                        <button
                            key={v.key}
                            type="button"
                            aria-current={v.on ? 'page' : undefined}
                            onClick={() => setParams(v.go)}
                            className={`-mb-px inline-flex h-9 shrink-0 items-center gap-1.5 border-b-2 px-2.5 text-sm whitespace-nowrap ${
                                v.on ? 'border-ink font-medium text-ink' : 'border-transparent text-ink-muted hover:border-line-strong hover:text-ink'
                            } ${v.key === '#trash' && tabs.length ? 'ms-auto' : ''}`}
                        >
                            {v.label}
                            {v.count !== undefined && (
                                <span className={`rounded-full px-1.5 text-xs tabular-nums ${v.on ? 'bg-ink text-canvas' : 'bg-ink/[0.06] text-ink-muted'}`}>{countFormat.format(v.count)}</span>
                            )}
                        </button>
                        </Fragment>
                    ))}
                    {!resource.can.trash && savedViews && <SavedViewTabs path={path} slug={resource.slug} url={url} navigate={navigate} notify={notify} />}
                </nav>
            )}
            <div className={`flex flex-wrap items-start justify-between gap-2 ${parent ? 'pb-3' : 'px-8 pb-4 max-md:px-4'}`}>
                <div className="min-w-0 flex-1 max-sm:basis-full">
                    {filterSpecs.length > 0 && (
                        <FilterBar filters={filterSpecs} values={filters} labels={{}} onChange={setFilters} path={path} slug={resource.slug} />
                    )}
                </div>
                <div className="relative flex items-center gap-2 whitespace-nowrap max-sm:w-full max-sm:flex-wrap [&>*]:shrink-0">
                    {savedViews && loneTab && !parent && saved.isSuccess && <SavedViewTabs path={path} slug={resource.slug} url={url} navigate={navigate} notify={notify} />}
                    {resource.import && creatable && resource.can.import && !parent && !trashed && <ImportButton path={path} resource={resource} notify={notify} />}
                    <ColumnPicker columns={allColumns} hidden={hidden} onChange={setHidden} />
                    {data && data.total > 0 && resource.can.export && (
                        <ExportLink href={exportURL(path, resource.slug, { page, trashed, tab, sort, search, filters, parent }, columns.map((c) => c.name))} />
                    )}
                </div>
            </div>

            <div className={parent ? 'relative' : 'relative min-h-64 flex-1 overflow-auto px-8 pb-8 max-md:px-4'}>
                {list.isError && !data ? (
                    <ErrorState error={list.error} onRetry={() => list.refetch()} />
                ) : (
                    <div className="overflow-hidden adm-card rounded-xl border border-line bg-surface shadow-card">
                        <div className="relative overflow-x-auto">
                            <table aria-label={parent ? parent.label : resource.label} className="adm-table w-full text-sm">
                                <thead>
                                    <tr className="border-b border-line bg-surface-sunken/60">
                                        {selectable && (
                                            <th scope="col" className="w-10 ps-4">
                                                <Checkbox
                                                    label={t.selectAll}
                                                    disabled={outgoing}
                                                    checked={pageIds.length > 0 && pageIds.every((id) => selected.has(id))}
                                                    mixed={pageIds.some((id) => selected.has(id)) && !pageIds.every((id) => selected.has(id))}
                                                    onChange={(on) => setSelected(on ? new Set([...selected, ...pageIds]) : new Set([...selected].filter((id) => !pageIds.includes(id))))}
                                                />
                                            </th>
                                        )}
                                        {columns.map((c) => (
                                            <th key={c.name} scope="col" aria-sort={!c.sortable ? undefined : activeSort === c.name ? 'ascending' : activeSort === `-${c.name}` ? 'descending' : 'none'} className={`h-10 text-start text-xs font-medium whitespace-nowrap text-ink-muted ${cellPad(c)} ${c.type === 'number' ? 'text-end' : ''}`}>
                                                {c.sortable ? (
                                                    <button onClick={() => toggleSort(c)} aria-label={t.sortBy(c.label)} className="-mx-1 inline-flex items-center gap-1 rounded px-1 py-0.5 hover:text-ink">
                                                        {c.label}
                                                        <SortIcon state={activeSort === c.name ? 'asc' : activeSort === `-${c.name}` ? 'desc' : 'none'} />
                                                    </button>
                                                ) : (
                                                    c.label || <span className="sr-only">{c.name.replaceAll('_', ' ')}</span>
                                                )}
                                                {c.help && <Hint label={c.label} text={c.help} />}
                                            </th>
                                        ))}
                                        {hasMenu && <th scope="col" className={`w-12 ${pinned} bg-[color-mix(in_oklab,var(--color-surface-sunken)_60%,var(--color-surface))]`}><span className="sr-only">{t.rowActions}</span></th>}
                                    </tr>
                                </thead>
                                <tbody className={list.isFetching && list.isPlaceholderData ? 'opacity-60 transition-opacity' : ''}>
                                    {data?.data.map((row) => (
                                        <tr
                                            key={String(row.id)}
                                            onClick={openRow(row.id)}
                                            aria-selected={selectable ? selected.has(row.id) : undefined}
                                            className={`group cursor-pointer border-b border-line transition-colors last:border-0 ${selected.has(row.id) ? 'bg-accent-soft/60' : 'hover:bg-surface-sunken/50'}`}
                                        >
                                            {selectable && (
                                                <td className="w-10 ps-4" onClick={(e) => e.stopPropagation()}>
                                                    <Checkbox label={`${t.selectRow}: ${rowName(row)}`} checked={selected.has(row.id)} disabled={outgoing} onChange={(on) => toggle(row.id, on)} />
                                                </td>
                                            )}
                                            {columns.map((c, i) => (
                                                <td key={c.name} className={`h-11 whitespace-nowrap ${cellPad(c)} ${c.type === 'number' ? 'text-end' : ''}`}>
                                                    {c.type === 'toggle' && toggleable(c) && !trashed ? (
                                                        <InlineToggle path={path} slug={resource.slug} row={row} column={c} listKey={listKey} disabled={outgoing} notify={notify} />
                                                    ) : inlineField(c) && !trashed ? (
                                                        <InlineEdit path={path} slug={resource.slug} row={row} column={c} field={inlineField(c)!} listKey={listKey} disabled={outgoing} notify={notify} label={relationLabel(c, row)} />
                                                    ) : i === linkColumn && !trashed ? (
                                                        <a ref={wasOpened(row.id) ? openedRow : undefined} href={`${listURL}/${row.id}`} onClick={go(`${listURL}/${row.id}`)} className="font-medium hover:underline">
                                                            <Cell column={c} value={row[c.name]} label={relationLabel(c, row)} names={data?.labels?.[c.name]} />
                                                        </a>
                                                    ) : (
                                                        <Cell column={c} value={row[c.name]} label={relationLabel(c, row)} names={data?.labels?.[c.name]} linked />
                                                    )}
                                                </td>
                                            ))}
                                            {hasMenu && (
                                                <td className={`w-12 pe-2 text-end ${pinned} ${selected.has(row.id) ? 'bg-[color-mix(in_oklab,var(--color-accent-soft)_60%,var(--color-surface))]' : 'bg-surface group-hover:bg-[color-mix(in_oklab,var(--color-surface-sunken)_50%,var(--color-surface))]'}`}>
                                                    <RowMenu
                                                        name={rowName(row)}
                                                        actions={available(allowed, row)}
                                                        disabled={outgoing}
                                                        editHref={editable && !trashed ? `${listURL}/${row.id}/edit` : undefined}
                                                        onEdit={inDialog({ id: String(row.id) }, `${listURL}/${row.id}/edit`)}
                                                        onRun={(a) => actions.start(a, [row.id])}
                                                    />
                                                </td>
                                            )}
                                        </tr>
                                    ))}
                                </tbody>
                                {data && data.total > 0 && columns.some((c) => c.summary?.length) && (
                                    <tfoot>
                                        <tr className="border-t border-line-strong bg-surface-sunken/50 align-top text-[13px]">
                                            {selectable && <td />}
                                            {columns.map((c, i) => (
                                                <td key={c.name} className={`py-2 tabular-nums ${cellPad(c)} ${c.type === 'number' ? 'text-end' : ''}`}>
                                                    {c.summary?.length ? (
                                                        <span className="flex flex-col gap-0.5">
                                                            {c.summary.map((fn) => data.summary?.[c.name]?.[fn] !== undefined && (
                                                                <span key={fn} className="whitespace-nowrap">
                                                                    <span className="me-1.5 text-xs text-ink-faint">{fn === 'sum' ? t.sum : t.avg}</span>
                                                                    <span className="font-medium">{c.type === 'money' ? formatMoney(Math.round(data.summary![c.name][fn]!), c.currency, c.whole) : formatTotal(data.summary![c.name][fn]!, fn, data.data.some((row) => typeof row[c.name] === 'string'))}</span>
                                                                </span>
                                                            ))}
                                                        </span>
                                                    ) : i === columns.findIndex((x) => x.type !== 'image') ? (
                                                        <span className="text-xs whitespace-nowrap text-ink-faint">{t.allPages(data.total)}</span>
                                                    ) : null}
                                                </td>
                                            ))}
                                            {hasMenu && <td className={`${pinned} bg-surface-sunken`} />}
                                        </tr>
                                    </tfoot>
                                )}
                            </table>
                        </div>

                        {(list.isPending || pastEnd) && (
                            <div className="grid h-40 place-items-center"><LoaderCircle className="size-5 animate-spin text-ink-faint" /></div>
                        )}
                        {data && data.data.length === 0 && !pastEnd && (
                            <div className="px-4 py-12 text-center text-sm text-ink-muted">
                                <p>{search ? t.noResults : filtered ? t.noFilterResults : trashed ? t.trashEmpty : t.empty}</p>
                                {/* An empty list offers its first record where the eye already is. */}
                                {!search && !filtered && !trashed && creatable && (
                                    <a
                                        href={newURL}
                                        onClick={inDialog({}, newURL)}
                                        className="mt-4 inline-flex h-9 items-center gap-1.5 rounded-md border border-line-strong bg-surface px-3.5 text-sm font-medium text-ink shadow-card hover:bg-surface-sunken"
                                    >
                                        <Plus className="size-4" />
                                        {resource.singular ? t.create(resource.singular) : t.newRecord}
                                    </a>
                                )}
                            </div>
                        )}

                        {data && data.total > 0 && !pastEnd && (
                            <footer className="flex items-center justify-between gap-4 border-t border-line px-4 py-2.5 text-sm text-ink-muted">
                                <span className="tabular-nums">{t.showing(from, to, data.total)}</span>
                                <div className="flex items-center gap-1">
                                    <span className="me-3"><PageSize value={perPage} onChange={(n) => { setPerPage(n); setParams({ page: 1 }); }} /></span>
                                    <span className="me-2 tabular-nums max-sm:hidden">{t.page(data.current_page, data.last_page)}</span>
                                    <PageButton label={t.previous} disabled={data.current_page <= 1} onClick={() => setParams({ page: data.current_page - 1 })}>
                                        <ChevronLeft className="size-4 rtl:-scale-x-100" />
                                    </PageButton>
                                    <PageButton label={t.next} disabled={data.current_page >= data.last_page} onClick={() => setParams({ page: data.current_page + 1 })}>
                                        <ChevronRight className="size-4 rtl:-scale-x-100" />
                                    </PageButton>
                                </div>
                            </footer>
                        )}
                    </div>
                )}
            </div>

            <SelectionBar
                actions={allowed}
                count={selected.size}
                onRun={(a) => actions.start(a, [...selected])}
                onClear={() => setSelected(new Set())}
            />
            {actions.dialog}
            {related && parent && (
                <RelatedForm
                    path={path}
                    resource={resource}
                    id={related.id}
                    parent={parent}
                    navigate={navigate}
                    notify={notify}
                    onClose={() => setRelated(null)}
                />
            )}
        </div>
    );
}

export function Checkbox({ label, checked, mixed, disabled, onChange }: { label: string; checked: boolean; mixed?: boolean; disabled?: boolean; onChange: (on: boolean) => void }) {
    return (
        <input
            type="checkbox"
            aria-label={label}
            checked={checked}
            disabled={disabled}
            ref={(el) => {
                if (el) el.indeterminate = !!mixed;
            }}
            onChange={(e) => onChange(e.target.checked)}
            className="size-4 cursor-pointer rounded border-line-strong accent-accent disabled:cursor-default"
        />
    );
}

function SortIcon({ state }: { state: 'asc' | 'desc' | 'none' }) {
    if (state === 'asc') return <ArrowUp className="size-3.5 text-ink" />;
    if (state === 'desc') return <ArrowDown className="size-3.5 text-ink" />;
    return <ChevronsUpDown className="size-3.5 text-ink-faint" />;
}

function PageButton({ label, disabled, onClick, children }: { label: string; disabled: boolean; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            aria-label={label}
            title={label}
            disabled={disabled}
            onClick={onClick}
            className="grid size-8 place-items-center rounded-md border border-line-strong bg-surface text-ink hover:bg-surface-sunken disabled:cursor-not-allowed disabled:opacity-40"
        >
            {children}
        </button>
    );
}

// cellPad keeps image columns narrow and snug against the next column.
// pinned keeps a row's menu at the right edge while a wide table scrolls
// under it: on a phone the menu was out of sight, and scrolling to it took
// the record's name away. The fade before it has the cell's own colour. A
// pinned cell is a layer of its own, so the one whose menu is open goes
// above the cells of the rows below it.
const pinned = "sticky end-0 before:pointer-events-none before:absolute before:inset-y-0 before:-start-3 before:w-3 before:bg-inherit before:[mask-image:linear-gradient(to_left,#000,transparent)] before:content-[''] has-aria-expanded:z-20";

function cellPad(c: ColumnSpec): string {
    return c.type === 'image' ? 'w-12 pe-0 ps-4' : 'px-4';
}
