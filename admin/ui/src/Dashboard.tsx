import { useQuery } from '@tanstack/react-query';
import { ArrowRight, LoaderCircle, Plus } from 'lucide-react';

import { Centered, ErrorState } from './App';
import { fetchDashboard, type ColumnSpec, type ResourceSchema, type Row } from './api';
import { Cell } from './cells';
import { locale, t } from './i18n';
import { PageTitle } from './PageTitle';
import { Widgets } from './Widgets';
import { iconFor } from './icons';

interface Props {
    path: string;
    resources: ResourceSchema[];
    go: (to: string) => (e: React.MouseEvent) => void;
}

// Dashboard is the panel's home: one section per resource, with its count
// in the heading and its latest records below, so the page is a working
// index rather than a wall of numbers.
export function Dashboard({ path, resources, go }: Props) {
    const data = useQuery({ queryKey: ['dashboard'], queryFn: () => fetchDashboard(path) });

    if (data.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    if (data.isError) return <ErrorState error={data.error} onRetry={() => data.refetch()} />;

    const bySlug = new Map(data.data.resources.map((r) => [r.slug, r]));

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-6xl px-8 pt-8 pb-16 max-md:px-4 max-md:pt-5">
                <header className="mb-7 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                    <PageTitle>{t.overview}</PageTitle>
                    {/* eslint-disable-next-line react/purity -- today's date, read when the page draws */}
                    <p className="text-sm text-ink-muted">{today.format(new Date())}</p>
                </header>
                <Widgets path={path} />
                {resources.length === 0 && <Welcome />}
                <div className="grid items-start gap-5 lg:grid-cols-2">
                    {resources.map((r) => {
                        // The server leaves out what has no place here: all of
                        // them, or one that is not in the menu.
                        const stats = bySlug.get(r.slug);
                        return stats && (
                            <ResourceSection
                                key={r.slug}
                                path={path}
                                resource={r}
                                total={stats.total}
                                rows={stats.recent}
                                labels={stats.labels}
                                go={go}
                            />
                        );
                    })}
                </div>
            </div>
        </div>
    );
}

// Welcome is the home of a panel without a resource yet, a new app's: what
// will be here, and where to start, rather than an empty page.
function Welcome() {
    return (
        <section className="adm-card max-w-2xl rounded-xl border border-line bg-surface p-6 shadow-card">
            <h2 className="text-base font-semibold">{t.welcomeTitle}</h2>
            <p className="mt-1.5 text-sm text-ink-muted">{t.welcomeBody}</p>
            <a
                href="https://tungstengo.com/docs/quick-start/"
                target="_blank"
                rel="noreferrer"
                className="mt-4 inline-flex h-9 items-center gap-1.5 rounded-md bg-ink px-3.5 text-sm font-medium text-canvas shadow-lift hover:opacity-90"
            >
                {t.quickStart}
                <ArrowRight className="size-4 rtl:-scale-x-100" />
            </a>
        </section>
    );
}

const today = new Intl.DateTimeFormat(locale, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });

function ResourceSection({ path, resource, total, rows, labels, go }: {
    path: string;
    resource: ResourceSchema;
    total: number;
    rows: Row[];
    labels?: Record<string, Record<string, string>>;
    go: (to: string) => (e: React.MouseEvent) => void;
}) {
    const Icon = iconFor(resource.icon);
    const listURL = `${path}/r/${resource.slug}`;
    const canOpen = resource.form.length > 0 && resource.can.update;
    const canCreate = resource.form.length > 0 && resource.can.create;

    // A picture, an image column or a media library's first file, leads
    // each line; the title is the first column that says something on its
    // own (not a picture, a badge or a yes/no), else the first that is not
    // a picture.
    const isPicture = (c: ColumnSpec) => c.type === 'image' || c.type === 'media';
    const isMark = (c: ColumnSpec) => c.type === 'badge' || c.type === 'boolean' || c.type === 'toggle';
    const thumb = resource.table.find(isPicture);
    const main = resource.table.find((c) => !isPicture(c) && !isMark(c)) ?? resource.table.find((c) => !isPicture(c));
    const rest = resource.table.filter((c) => c !== main && c !== thumb);
    // A second value gives each line context: a relation, else a badge.
    const secondary = rest.find((c) => c.type === 'relation') ?? rest.find((c) => c.type === 'badge');
    // And the time: when it was created, as the lines are the newest.
    const when = rest.find((c) => c.type === 'date' && c.name === 'created_at') ?? rest.find((c) => c.type === 'date');

    const labelFor = (c: ColumnSpec | undefined, row: Row) =>
        c && (c.type === 'relation' || c.type === 'image') && row[c.name] != null ? labels?.[c.name]?.[String(row[c.name])] : undefined;

    return (
        <section aria-labelledby={`dash-${resource.slug}`} className="overflow-hidden adm-card rounded-xl border border-line bg-surface shadow-card">
            <header className="flex items-center gap-3 px-4 pt-4 pb-3">
                <span className="grid size-8 shrink-0 place-items-center rounded-md bg-surface-sunken text-ink-muted">
                    <Icon className="size-4" strokeWidth={1.75} />
                </span>
                <div className="min-w-0 flex-1">
                    <h2 id={`dash-${resource.slug}`} className="truncate text-[15px] font-semibold">
                        <a href={listURL} onClick={go(listURL)} className="hover:underline">{resource.label}</a>
                    </h2>
                    <p className="text-sm text-ink-muted tabular-nums">{t.records(total)}</p>
                </div>
                {canCreate && (
                    <a
                        href={`${listURL}/create`}
                        onClick={go(`${listURL}/create`)}
                        aria-label={resource.singular ? t.create(resource.singular) : t.newRecord}
                        title={resource.singular ? t.create(resource.singular) : t.newRecord}
                        className="grid size-8 place-items-center rounded-md border border-line-strong text-ink-muted hover:bg-surface-sunken hover:text-ink"
                    >
                        <Plus className="size-4" />
                    </a>
                )}
            </header>

            {rows.length === 0 ? (
                <p className="border-t border-line px-4 py-8 text-center text-sm text-ink-muted">{t.nothingYet}</p>
            ) : (
                <ul className="border-t border-line">
                    {rows.map((row) => {
                        const href = canOpen ? `${listURL}/${row.id}` : listURL;
                        return (
                            <li key={String(row.id)} className="border-b border-line last:border-0">
                                <a href={href} onClick={go(href)} className="flex h-12 items-center gap-3 px-4 text-sm hover:bg-surface-sunken/50">
                                    {thumb && <Cell column={thumb} value={row[thumb.name]} label={labelFor(thumb, row)} names={labels?.[thumb.name]} />}
                                    <span className="min-w-0 flex-1 truncate font-medium">
                                        {main ? <Cell column={main} value={row[main.name]} label={labelFor(main, row)} /> : `#${row.id}`}
                                    </span>
                                    {secondary && (
                                        <span className="shrink-0 text-ink-muted max-sm:hidden">
                                            <Cell column={secondary} value={row[secondary.name]} label={labelFor(secondary, row)} />
                                        </span>
                                    )}
                                    {when && (
                                        <span className="w-24 shrink-0 text-end text-xs text-ink-faint">
                                            <Cell column={{ ...when, since: true }} value={row[when.name]} />
                                        </span>
                                    )}
                                </a>
                            </li>
                        );
                    })}
                </ul>
            )}

            <a href={listURL} onClick={go(listURL)} className="flex items-center justify-between border-t border-line px-4 py-2.5 text-sm text-ink-muted hover:bg-surface-sunken/50 hover:text-ink">
                {t.viewAll}
                <ArrowRight className="size-4 rtl:-scale-x-100" />
            </a>
        </section>
    );
}
