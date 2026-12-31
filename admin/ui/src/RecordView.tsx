import { useQuery } from '@tanstack/react-query';
import { LoaderCircle, Pencil } from 'lucide-react';

import { available, RowMenu, useActionRunner } from './Actions';
import { Centered, ErrorState } from './App';
import { fetchView, type ColumnSpec, type ResourceSchema, type Row } from './api';
import { RecordHistory } from './Activity';
import { Breadcrumbs } from './Breadcrumbs';
import { Cell } from './cells';
import { InlineEdit, inlineField } from './DetailEdit';
import { filesOf } from './fields-rich';
import { Hint } from './Hint';
import { t } from './i18n';
import { PageTitle, titleStyle } from './PageTitle';
import { ResourceList } from './ResourceList';
import { textOf } from './contentLocale';

interface Props {
    path: string;
    resources: ResourceSchema[];
    resource: ResourceSchema;
    id: string;
    url: URL;
    navigate: (to: string, replace?: boolean) => void;
    notify: (message: string, failed?: boolean) => void;
    history: boolean; // the activity log is on
}

// RecordView is a record's detail page: its values, its actions, and the
// lists of records that point at it.
export function RecordView({ path, resources, resource, id, url, navigate, notify, history }: Props) {
    const listURL = `${path}/r/${resource.slug}`;
    const view = useQuery({ queryKey: ['view', resource.slug, id], queryFn: () => fetchView(path, resource.slug, id) });
    const actions = useActionRunner(path, resource, notify, () => {}, (a) => {
        if (a.name === 'delete') navigate(listURL);
    });

    const go = (to: string) => (e: React.MouseEvent) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        e.preventDefault();
        navigate(to);
    };

    if (view.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    if (view.isError) return <ErrorState error={view.error} onRetry={() => view.refetch()} />;

    const { data, labels, columns, waiting } = view.data;
    const label = (c: ColumnSpec) =>
        (c.type === 'relation' || c.type === 'image') && data[c.name] != null ? labels?.[c.name]?.[String(data[c.name])] : undefined;
    const title = titleOf(columns, data);
    const editable = resource.form.length > 0 && resource.can.update;
    const rowActions = available(resource.actions.filter((a) => !a.trash && !a.denied && (a.row || a.name === 'delete') && (a.name !== 'delete' || resource.can.delete)), data);
    const editURL = `${listURL}/${id}/edit`;
    // The header shows the first image and the title; the body the rest.
    // A value whose form field can be edited on its own gets a pencil.
    // (a plain function, not a component, so an open editor survives the page redrawing)
    const inline = (c: ColumnSpec, node: React.ReactNode) => {
        const f = waiting?.includes(c.name) ? undefined : inlineField(resource, c.name);
        return f ? <InlineEdit key={`${f.name}`} path={path} resource={resource} id={id} field={f}>{node}</InlineEdit> : node;
    };
    const picture = columns.find((c) => c.type === 'image');
    // One of several pictures leads the header, and all of them have their row.
    const held = picture && data[picture.name];
    const several = typeof held === 'string' && held.startsWith('[');
    const pictureURL = picture && (several ? filesOf(held).map((p) => labels?.[picture.name]?.[p]).find(Boolean) : label(picture));
    const shown = columns.filter((c) => (c !== picture || several) && c.name !== titleColumn(columns)?.name);

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-5xl px-8 pt-6 pb-16 max-md:px-4">
                <Breadcrumbs items={[{ label: resource.label, href: listURL }, { label: title }]} go={go} />

                <header className="mt-3 mb-6 flex flex-wrap items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-3">
                        {pictureURL && <img src={pictureURL} alt="" className="size-11 shrink-0 rounded-lg border border-line object-cover" />}
                        <PageTitle className={`truncate ${titleStyle}`}>{title}</PageTitle>
                    </div>
                    <div className="flex items-center gap-2">
                        {editable && (
                            <a href={editURL} onClick={go(editURL)} className="inline-flex h-9 items-center gap-1.5 rounded-md bg-ink px-3.5 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90">
                                <Pencil className="size-4" />
                                {t.edit}
                            </a>
                        )}
                        {rowActions.length > 0 && (
                            <span className="rounded-md border border-line-strong bg-surface">
                                <RowMenu actions={rowActions} onRun={(a) => actions.start(a, [data.id])} />
                            </span>
                        )}
                    </div>
                </header>

                {shown.some((c) => c.type === 'section') ? (
                    <div className="flex flex-col gap-5">
                        {detailSections(shown).map((section, i) => (
                            <section key={i} className="adm-card rounded-xl border border-line bg-surface shadow-card">
                                {section.title && (
                                    <header className="border-b border-line px-5 py-3.5">
                                        <h2 className="text-[15px] font-semibold tracking-tight">{section.title}</h2>
                                        {section.help && <p className="mt-0.5 text-sm text-ink-muted">{section.help}</p>}
                                    </header>
                                )}
                                <dl className={`grid grid-cols-1 gap-x-6 gap-y-5 p-5 ${detailCols[section.columns ?? 2] ?? detailCols[2]}`}>
                                    {section.items.map((c) => (
                                        <div key={c.name} className={`min-w-0 ${c.span ? detailSpan[c.span] ?? '' : ''}`}>
                                            <dt className="text-xs font-medium text-ink-muted">{c.label}{c.help && <Hint label={c.label} text={c.help} />}</dt>
                                            <dd className="mt-1 min-w-0 text-sm break-words">
                                                {inline(c, <Cell column={c} value={data[c.name]} label={label(c)} names={labels?.[c.name]} full linked sub={resource.form.find((f) => f.name === c.name)?.fields} />)}
                                            </dd>
                                        </div>
                                    ))}
                                </dl>
                            </section>
                        ))}
                    </div>
                ) : (
                    <section className="adm-card rounded-xl border border-line bg-surface shadow-card">
                        <dl className="divide-y divide-line">
                            {shown.map((c) => (
                                <div key={c.name} className="grid gap-1 px-5 py-3 sm:grid-cols-[12rem_1fr] sm:gap-4">
                                    <dt className="text-sm text-ink-muted">{c.label}{c.help && <Hint label={c.label} text={c.help} />}</dt>
                                    <dd className="min-w-0 text-sm break-words">
                                        {inline(c, <Cell column={c} value={data[c.name]} label={label(c)} names={labels?.[c.name]} full linked sub={resource.form.find((f) => f.name === c.name)?.fields} />)}
                                    </dd>
                                </div>
                            ))}
                        </dl>
                    </section>
                )}

                {resource.relations.map((rel) => {
                    const related = resources.find((r) => r.slug === rel.resource);
                    if (!related) return null; // hidden from this user
                    return (
                        <section key={`${rel.resource}.${rel.foreign_key}`} className="mt-10">
                            <ResourceList
                                path={path}
                                resource={related}
                                url={url}
                                navigate={navigate}
                                notify={notify}
                                parent={{ slug: resource.slug, id, foreignKey: rel.foreign_key, label: rel.label }}
                            />
                        </section>
                    );
                })}
                {history && <RecordHistory path={path} resources={resources} resource={resource} id={id} go={go} />}
            </div>
            {actions.dialog}
        </div>
    );
}

interface DetailSection {
    title?: string;
    help?: string;
    columns?: number;
    items: ColumnSpec[];
}

// detailSections groups the detail columns by their Section markers;
// columns before the first marker form an untitled section.
function detailSections(columns: ColumnSpec[]): DetailSection[] {
    const out: DetailSection[] = [{ items: [] }];
    for (const c of columns) {
        if (c.type === 'section') out.push({ title: c.label, help: c.help, columns: c.columns, items: [] });
        else out[out.length - 1].items.push(c);
    }
    return out.filter((s) => s.items.length > 0);
}

// Tailwind needs whole class names, so the grids are spelled out.
const detailCols: Record<number, string> = { 1: '', 2: 'sm:grid-cols-2', 3: 'sm:grid-cols-2 lg:grid-cols-3', 4: 'sm:grid-cols-2 lg:grid-cols-4' };
const detailSpan: Record<number, string> = { 1: '', 2: 'sm:col-span-2', 3: 'sm:col-span-2 lg:col-span-3', 4: 'col-span-full' };

// titleColumn picks the column that names a record: the first text column.
function titleColumn(columns: ColumnSpec[]): ColumnSpec | undefined {
    return columns.find((c) => c.type === 'text');
}

export function titleOf(columns: ColumnSpec[], data: Row): string {
    const c = titleColumn(columns);
    const v = c && textOf(data[c.name]);
    return v || `#${data.id}`;
}
