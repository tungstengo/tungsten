// Dashboards users build themselves: the list of theirs and those shared
// with everyone, one dashboard's widgets, and the editor that adds them.
// Every number comes from the server with the viewer's own rights.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowDown, ArrowUp, LayoutGrid, LoaderCircle, Pencil, Plus, Share2, Trash2, X } from 'lucide-react';
import { useState } from 'react';

import {
    createDashboard,
    deleteDashboard,
    fetchUserDashboard,
    fetchDashboardData,
    fetchDashboards,
    updateDashboard,
    type ChartData,
    type DashboardSource,
    type DashboardWidget,
    type DashboardWidgetData,
    type WidgetData,
} from './api';
import { Centered, ErrorState } from './App';
import { locale, t } from './i18n';
import { formatMoney } from './money';
import { PageTitle, titleStyle } from './PageTitle';
import { PartFailed, WidgetGrid } from './Widgets';

const box = 'adm-card rounded-xl border border-line bg-surface shadow-card';
const select = 'adm-input h-9 w-full rounded-md border border-line-strong bg-surface px-2.5 text-sm';
const button = 'inline-flex h-9 items-center gap-1.5 rounded-md px-3 text-sm font-medium';

export function DashboardsPage({ path, id, navigate, notify }: { path: string; id?: string; navigate: (to: string) => void; notify: (m: string) => void }) {
    return id ? <DashboardView path={path} id={id} navigate={navigate} notify={notify} /> : <DashboardList path={path} navigate={navigate} />;
}

function DashboardList({ path, navigate }: { path: string; navigate: (to: string) => void }) {
    const list = useQuery({ queryKey: ['dashboards'], queryFn: () => fetchDashboards(path) });
    const [name, setName] = useState('');
    const create = useMutation({
        mutationFn: () => createDashboard(path, name.trim()),
        onSuccess: (res) => navigate(`${path}/dashboards/${res.id}`),
    });
    if (list.isError) return <ErrorState error={list.error} onRetry={() => list.refetch()} />;
    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-3xl px-8 pt-8 pb-16 max-md:px-4">
                <PageTitle>{t.dashboardsTitle}</PageTitle>
                <p className="mt-0.5 mb-6 text-sm text-ink-muted">{t.dashboardsIntro}</p>
                <form
                    className="mb-6 flex gap-2"
                    onSubmit={(e) => {
                        e.preventDefault();
                        if (name.trim()) create.mutate();
                    }}
                >
                    <label className="sr-only" htmlFor="new-dashboard">{t.dashboardName}</label>
                    <input id="new-dashboard" value={name} maxLength={80} onChange={(e) => setName(e.target.value)} placeholder={t.dashboardName} className={`${select} px-3`} />
                    <button type="submit" disabled={!name.trim() || create.isPending} className={`${button} shrink-0 bg-ink text-canvas disabled:opacity-50`}>
                        <Plus className="size-4" aria-hidden />
                        {t.newDashboard}
                    </button>
                </form>
                {list.isPending ? (
                    <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>
                ) : list.data.data.length === 0 ? (
                    <p className={`${box} p-6 text-sm text-ink-muted`}>{t.noDashboards}</p>
                ) : (
                    <ul className={`${box} divide-y divide-line`}>
                        {list.data.data.map((d) => (
                            <li key={d.id}>
                                <a href={`${path}/dashboards/${d.id}`} onClick={(e) => { e.preventDefault(); navigate(`${path}/dashboards/${d.id}`); }} className="flex items-center gap-3 px-5 py-3.5 hover:bg-surface-sunken/60">
                                    <LayoutGrid className="size-4 text-ink-faint" aria-hidden />
                                    <span className="flex-1 font-medium">{d.name}</span>
                                    {d.shared && <span className="inline-flex items-center gap-1 text-xs text-ink-muted"><Share2 className="size-3.5" aria-hidden />{d.mine ? t.sharedByYou : t.sharedWithYou}</span>}
                                </a>
                            </li>
                        ))}
                    </ul>
                )}
            </div>
        </div>
    );
}

function DashboardView({ path, id, navigate, notify }: { path: string; id: string; navigate: (to: string) => void; notify: (m: string) => void }) {
    const queries = useQueryClient();
    const board = useQuery({ queryKey: ['dashboard', id], queryFn: () => fetchUserDashboard(path, id) });
    const data = useQuery({ queryKey: ['dashboard', id, 'data'], queryFn: () => fetchDashboardData(path, id) });
    const sources = useQuery({ queryKey: ['dashboards'], queryFn: () => fetchDashboards(path) });
    const [editing, setEditing] = useState(false);
    const [adding, setAdding] = useState(false);

    const save = useMutation({
        mutationFn: (patch: Parameters<typeof updateDashboard>[2]) => updateDashboard(path, id, patch),
        onSuccess: () => {
            queries.invalidateQueries({ queryKey: ['dashboard', id] });
            queries.invalidateQueries({ queryKey: ['dashboards'] });
        },
        onError: (e) => notify(e.message),
    });
    const remove = useMutation({
        mutationFn: () => deleteDashboard(path, id),
        onSuccess: () => {
            queries.invalidateQueries({ queryKey: ['dashboards'] });
            navigate(`${path}/dashboards`);
        },
    });

    if (board.isError) return <ErrorState error={board.error} onRetry={() => board.refetch()} />;
    if (board.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    const d = board.data;
    const widgets = d.widgets;
    const setWidgets = (next: DashboardWidget[]) => save.mutate({ widgets: next });
    const byId = new Map((data.data?.data ?? []).map((w) => [w.id, w]));

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-6xl px-8 pt-8 pb-16 max-md:px-4">
                <div className="mb-6 flex flex-wrap items-center gap-3">
                    <PageTitle className={`me-auto ${titleStyle}`}>{d.name}</PageTitle>
                    {d.mine && (
                        <>
                            <label className="inline-flex items-center gap-2 text-sm text-ink-muted">
                                <input type="checkbox" checked={d.shared} onChange={(e) => save.mutate({ shared: e.target.checked })} className="size-4" />
                                {t.shareWithEveryone}
                            </label>
                            <button type="button" onClick={() => { setEditing(!editing); setAdding(false); }} className={`${button} border border-line-strong bg-surface hover:bg-surface-sunken`}>
                                {editing ? <X className="size-4" aria-hidden /> : <Pencil className="size-4" aria-hidden />}
                                {editing ? t.doneEditing : t.edit}
                            </button>
                        </>
                    )}
                </div>

                {widgets.length === 0 && !adding && (
                    <div className={`${box} flex flex-col items-center gap-3 p-10 text-center`}>
                        <p className="text-sm text-ink-muted">{d.mine ? t.emptyDashboard : t.emptySharedDashboard}</p>
                        {d.mine && <button type="button" onClick={() => { setEditing(true); setAdding(true); }} className={`${button} bg-ink text-canvas`}><Plus className="size-4" aria-hidden />{t.addWidget}</button>}
                    </div>
                )}

                {data.isError && <PartFailed onRetry={() => data.refetch()} />}
                <div className="grid gap-5 lg:grid-cols-2">
                    {widgets.map((w, i) => (
                        <div key={w.id} className={`flex flex-col gap-2 ${w.size === 'half' ? '' : 'lg:col-span-2'}`}>
                            {editing && (
                                <div className="flex items-center justify-end gap-1">
                                    <button type="button" aria-label={t.moveUp} disabled={i === 0} onClick={() => { const n = [...widgets]; [n[i - 1], n[i]] = [n[i], n[i - 1]]; setWidgets(n); }} className="grid size-7 place-items-center rounded text-ink-muted hover:bg-surface-sunken disabled:opacity-30"><ArrowUp className="size-4" /></button>
                                    <button type="button" aria-label={t.moveDown} disabled={i === widgets.length - 1} onClick={() => { const n = [...widgets]; [n[i + 1], n[i]] = [n[i], n[i + 1]]; setWidgets(n); }} className="grid size-7 place-items-center rounded text-ink-muted hover:bg-surface-sunken disabled:opacity-30"><ArrowDown className="size-4" /></button>
                                    <button type="button" aria-label={t.removeWidget} onClick={() => setWidgets(widgets.filter((x) => x.id !== w.id))} className="grid size-7 place-items-center rounded text-danger hover:bg-danger-soft"><Trash2 className="size-4" /></button>
                                </div>
                            )}
                            <WidgetTile widget={w} data={byId.get(w.id)} loading={data.isPending || data.isFetching} sources={sources.data?.sources ?? []} />
                        </div>
                    ))}
                </div>

                {editing && (
                    <div className="mt-6">
                        {adding ? (
                            <WidgetEditor
                                sources={sources.data?.sources ?? []}
                                onCancel={() => setAdding(false)}
                                onAdd={(w) => {
                                    setWidgets([...widgets, w]);
                                    setAdding(false);
                                }}
                            />
                        ) : (
                            <div className="flex flex-wrap gap-2">
                                <button type="button" onClick={() => setAdding(true)} className={`${button} bg-ink text-canvas`}><Plus className="size-4" aria-hidden />{t.addWidget}</button>
                                <button type="button" onClick={() => { if (window.confirm(t.deleteDashboardQ)) remove.mutate(); }} className={`${button} text-danger hover:bg-danger-soft`}><Trash2 className="size-4" aria-hidden />{t.deleteDashboard}</button>
                            </div>
                        )}
                    </div>
                )}
            </div>
        </div>
    );
}

// WidgetTile draws one widget with the dashboard's own chart pieces.
function WidgetTile({ widget, data, loading, sources }: { widget: DashboardWidget; data?: DashboardWidgetData; loading: boolean; sources: DashboardSource[] }) {
    const label = widget.title || autoTitle(widget, sources);
    if (!data) {
        return <div className={`${box} grid h-28 place-items-center`}>{loading ? <LoaderCircle className="size-5 animate-spin text-ink-faint" /> : null}</div>;
    }
    if (data.failed) {
        return <div className={`${box} p-5`}><h2 className="text-[15px] font-semibold tracking-tight">{label}</h2><p className="mt-2 text-sm text-ink-muted">{t.widgetNotVisible}</p></div>;
    }
    if (widget.type === 'table') {
        const rows = (data.data as { label: string; value: number }[]) ?? [];
        return (
            <section className={`${box} p-5`}>
                <h2 className="mb-3 text-[15px] font-semibold tracking-tight">{label}</h2>
                <table className="adm-table w-full text-sm">
                    <tbody>
                        {rows.map((r) => (
                            <tr key={r.label} className="border-t border-line first:border-0">
                                <td className="py-2">{r.label}</td>
                                <td className="py-2 text-end tabular-nums">{data.currency ? formatMoney(Math.round(r.value), data.currency) : new Intl.NumberFormat(locale).format(Math.round(r.value * 10) / 10)}</td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </section>
        );
    }
    // The dashboard's own grid sets the width; inside it the chart takes all of it.
    const period = widget.type === 'stat' && widget.date && widget.days ? t.lastDays(widget.days) : undefined;
    const w: WidgetData = { type: widget.type, label, description: period, currency: data.currency, data: data.data as ChartData, half: false };
    return <WidgetGrid widgets={[w]} />;
}

const metricLabel = (m: DashboardWidget['metric']) => ({ count: t.metricCount, sum: t.metricSum, avg: t.metricAvg, min: t.metricMin, max: t.metricMax })[m];

function autoTitle(w: DashboardWidget, sources: DashboardSource[]): string {
    // Another user's widget on something this user may not see comes bare.
    if (!w.resource) return t.widgetHidden;
    const s = sources.find((x) => x.slug === w.resource);
    const col = s?.numbers.find((c) => c.name === w.column)?.label;
    const metric = metricLabel(w.metric);
    // "Total" of a column named Total says it once.
    const of = w.metric !== 'count' && col && col.toLowerCase() !== metric.toLowerCase() ? ` ${col.toLowerCase()}` : '';
    const base = `${s?.label ?? w.resource}: ${metric}${of}`;
    const by = w.group ? s?.groups.find((g) => g.name === w.group)?.label : w.interval ? t.per(w.interval) : '';
    return by ? `${base}, ${by}` : base;
}

// WidgetEditor builds a widget from what the chosen resource offers.
function WidgetEditor({ sources, onAdd, onCancel }: { sources: DashboardSource[]; onAdd: (w: DashboardWidget) => void; onCancel: () => void }) {
    const [w, setW] = useState<DashboardWidget>(() => ({ id: '', type: 'stat', resource: sources[0]?.slug ?? '', metric: 'count', size: 'half' }));
    const src = sources.find((s) => s.slug === w.resource);
    const set = (patch: Partial<DashboardWidget>) => setW((x) => ({ ...x, ...patch }));
    const needsTime = w.type === 'line' || ((w.type === 'bar' || w.type === 'table') && !w.group);
    const ok = !!src && (w.metric === 'count' || !!w.column) && (!needsTime || (!!w.date && !!w.interval)) && !(w.interval && w.group);

    if (sources.length === 0) return <p className={`${box} p-5 text-sm text-ink-muted`}>{t.noSources}</p>;
    const field = (label: string, control: React.ReactNode) => (
        <label className="flex flex-col gap-1 text-sm">
            <span className="text-ink-muted">{label}</span>
            {control}
        </label>
    );
    return (
        <form
            className={`${box} grid gap-4 p-5 sm:grid-cols-2 lg:grid-cols-3`}
            onSubmit={(e) => {
                e.preventDefault();
                if (ok) onAdd({ ...w, id: Math.random().toString(36).slice(2, 10) });
            }}
        >
            {field(t.widgetSource, (
                <select className={select} value={w.resource} onChange={(e) => setW({ id: '', type: w.type, resource: e.target.value, metric: 'count', size: w.size })}>
                    {sources.map((s) => <option key={s.slug} value={s.slug}>{s.label}</option>)}
                </select>
            ))}
            {field(t.widgetType, (
                <select className={select} value={w.type} onChange={(e) => set({ type: e.target.value as DashboardWidget['type'] })}>
                    <option value="stat">{t.typeStat}</option>
                    <option value="line">{t.typeLine}</option>
                    <option value="bar">{t.typeBar}</option>
                    <option value="table">{t.typeTable}</option>
                </select>
            ))}
            {field(t.widgetMetric, (
                <select className={select} value={w.metric} onChange={(e) => set({ metric: e.target.value as DashboardWidget['metric'], column: e.target.value === 'count' ? undefined : (w.column ?? src?.numbers[0]?.name) })}>
                    <option value="count">{t.metricCount}</option>
                    {src && src.numbers.length > 0 && (['sum', 'avg', 'min', 'max'] as const).map((m) => <option key={m} value={m}>{metricLabel(m)}</option>)}
                </select>
            ))}
            {w.metric !== 'count' && field(t.widgetColumn, (
                <select className={select} value={w.column ?? ''} onChange={(e) => set({ column: e.target.value })}>
                    {src?.numbers.map((c) => <option key={c.name} value={c.name}>{c.label}</option>)}
                </select>
            ))}
            {src && src.dates.length > 0 && field(t.widgetDate, (
                <select className={select} value={w.date ?? ''} onChange={(e) => set({ date: e.target.value || undefined, interval: e.target.value ? w.interval : '' })}>
                    <option value="">{t.allTime}</option>
                    {src.dates.map((c) => <option key={c.name} value={c.name}>{c.label}</option>)}
                </select>
            ))}
            {w.date && field(t.widgetDays, (
                <input type="number" min={1} max={3660} className={select} value={w.days ?? ''} placeholder="30" onChange={(e) => set({ days: e.target.value ? Number(e.target.value) : undefined })} />
            ))}
            {w.type !== 'stat' && field(t.widgetBy, (
                <select
                    className={select}
                    value={w.interval ? `i:${w.interval}` : w.group ? `g:${w.group}` : ''}
                    onChange={(e) => {
                        const v = e.target.value;
                        set(v.startsWith('i:') ? { interval: v.slice(2) as DashboardWidget['interval'], group: undefined } : { group: v.slice(2) || undefined, interval: '' });
                    }}
                >
                    <option value="">—</option>
                    {w.date && (['day', 'week', 'month'] as const).map((i) => <option key={i} value={`i:${i}`}>{t.per(i)}</option>)}
                    {w.type !== 'line' && src?.groups.map((g) => <option key={g.name} value={`g:${g.name}`}>{g.label}</option>)}
                </select>
            ))}
            {src && src.tabs.length > 0 && field(t.widgetTab, (
                <select className={select} value={w.tab ?? ''} onChange={(e) => set({ tab: e.target.value || undefined })}>
                    <option value="">{t.allRecords}</option>
                    {src.tabs.map((tab) => <option key={tab.name} value={tab.name}>{tab.label}</option>)}
                </select>
            ))}
            {field(t.widgetTitle, <input className={select} maxLength={80} value={w.title ?? ''} placeholder={autoTitle(w, sources)} onChange={(e) => set({ title: e.target.value })} />)}
            {field(t.widgetSize, (
                <select className={select} value={w.size ?? 'half'} onChange={(e) => set({ size: e.target.value as 'half' | 'full' })}>
                    <option value="half">{t.sizeHalf}</option>
                    <option value="full">{t.sizeFull}</option>
                </select>
            ))}
            <div className="flex items-end gap-2 sm:col-span-2 lg:col-span-3">
                <button type="submit" disabled={!ok} className={`${button} bg-ink text-canvas disabled:opacity-50`}><Plus className="size-4" aria-hidden />{t.addWidget}</button>
                <button type="button" onClick={onCancel} className={`${button} text-ink-muted hover:bg-surface-sunken`}>{t.cancel}</button>
                {!ok && needsTime && <span className="text-sm text-ink-muted">{t.pickTimeOrGroup}</span>}
            </div>
        </form>
    );
}
