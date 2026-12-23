// An app's own page, built in Go from blocks: widgets, text, tables and
// forms. Blocks stack top to bottom; two half blocks share a row.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { LoaderCircle, TriangleAlert } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Controller, useForm } from 'react-hook-form';

import { Centered, ErrorState } from './App';
import { ApiError, fetchPage, pageFormURL, runPageForm, type BlockData } from './api';
import { Cell } from './cells';
import { ConfirmDialog } from './ConfirmDialog';
import { FieldInput } from './fields';
import { t } from './i18n';
import { ErrorBanner } from './ErrorBanner';
import { renderMarkdown } from './markdown';
import { conditionsOf } from './conditions';
import { PageTitle } from './PageTitle';
import { reveal } from './Reveal';
import { cellClass, FieldRow, gridClass, initialValues, missingRequired, sectionsOf, ShownWhen, type Values } from './RecordForm';
import { WidgetGrid } from './Widgets';

export function CustomPage({ path, slug, notify }: { path: string; slug: string; notify: (msg: string) => void }) {
    const page = useQuery({ queryKey: ['page', slug], queryFn: () => fetchPage(path, slug) });
    if (page.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    if (page.isError) return <ErrorState error={page.error} onRetry={() => page.refetch()} />;

    const { page: spec, blocks } = page.data;
    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-6xl px-8 pt-8 pb-16 max-md:px-4 max-md:pt-5">
                <header className="mb-7">
                    <PageTitle>{spec.label}</PageTitle>
                    {spec.description && <p className="mt-0.5 text-sm text-ink-muted">{spec.description}</p>}
                </header>
                <div className="grid items-start gap-5 lg:grid-cols-2">
                    {blocks.map((b, i) => (
                        <div key={i} className={`min-w-0 ${b.half ? '' : 'lg:col-span-2'}`}>
                            <Block path={path} slug={slug} block={b} notify={notify} />
                        </div>
                    ))}
                </div>
            </div>
        </div>
    );
}

function Block({ path, slug, block, notify }: { path: string; slug: string; block: BlockData; notify: (msg: string) => void }) {
    if (block.failed) {
        return (
            <Card block={block}>
                <p className="flex items-center gap-2 px-5 py-6 text-sm text-ink-muted">
                    <TriangleAlert className="size-4 text-ink-faint" />
                    {t.blockFailed}
                </p>
            </Card>
        );
    }
    switch (block.type) {
        case 'widgets':
            return <WidgetGrid widgets={block.widgets ?? []} />;
        case 'markdown': {
            const text = <div className="prose-admin max-w-3xl" dangerouslySetInnerHTML={{ __html: renderMarkdown(block.text ?? '') }} />;
            return block.label ? <Card block={block}><div className="px-5 pb-5">{text}</div></Card> : text;
        }
        case 'table':
            return <TableBlock block={block} />;
        case 'form':
            return <FormBlock path={path} slug={slug} block={block} notify={notify} />;
    }
}

function Card({ block, children, aside }: { block: BlockData; children: React.ReactNode; aside?: React.ReactNode }) {
    return (
        <section className="overflow-hidden adm-card rounded-xl border border-line bg-surface shadow-card">
            {(block.label || block.description) && (
                <header className="flex items-start gap-3 px-5 pt-4 pb-3">
                    <div className="min-w-0 flex-1">
                        {block.label && <h2 className="text-[15px] font-semibold tracking-tight">{block.label}</h2>}
                        {block.description && <p className="mt-0.5 text-sm text-ink-muted">{block.description}</p>}
                    </div>
                    {aside}
                </header>
            )}
            {children}
        </section>
    );
}

// Sideways scrolls a table wider than the page. While it does it is a stop for
// Tab, so that the arrow keys can scroll it: nothing inside takes the focus.
function Sideways({ label, children }: { label?: string; children: React.ReactNode }) {
    const box = useRef<HTMLDivElement>(null);
    const [wide, setWide] = useState(false);
    useEffect(() => {
        const el = box.current!;
        const watch = new ResizeObserver(() => setWide(el.scrollWidth > el.clientWidth));
        for (const each of [el, el.firstElementChild]) if (each) watch.observe(each);
        return () => watch.disconnect();
    }, []);
    return (
        <div ref={box} {...(wide && { tabIndex: 0, role: 'region', 'aria-label': label })} className="overflow-x-auto border-t border-line focus-visible:-outline-offset-2">
            {children}
        </div>
    );
}

function TableBlock({ block }: { block: BlockData }) {
    const columns = block.columns ?? [];
    const rows = block.rows ?? [];
    return (
        <Card block={block} aside={<span className="pt-0.5 text-sm text-ink-faint tabular-nums">{t.records(rows.length)}</span>}>
            {rows.length === 0 ? (
                <p className="border-t border-line px-5 py-8 text-center text-sm text-ink-muted">{block.empty || t.nothingYet}</p>
            ) : (
                <Sideways label={block.label}>
                    <table aria-label={block.label} className="adm-table w-full text-sm">
                        <thead>
                            <tr className="border-b border-line bg-surface-sunken/60">
                                {columns.map((c) => (
                                    <th key={c.name} scope="col" className={`h-10 px-5 text-start text-xs font-medium whitespace-nowrap text-ink-muted ${c.type === 'number' ? 'text-end' : ''}`}>
                                        {c.label}
                                    </th>
                                ))}
                            </tr>
                        </thead>
                        <tbody>
                            {rows.map((row, i) => (
                                <tr key={i} className="border-b border-line last:border-0">
                                    {columns.map((c) => (
                                        <td key={c.name} className={`h-11 px-5 whitespace-nowrap ${c.type === 'number' ? 'text-end tabular-nums' : ''}`}>
                                            <Cell column={c} value={row[c.name]} />
                                        </td>
                                    ))}
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </Sideways>
            )}
        </Card>
    );
}

function FormBlock({ path, slug, block, notify }: { path: string; slug: string; block: BlockData; notify: (msg: string) => void }) {
    const form = block.form ?? [];
    const queries = useQueryClient();
    const { control, handleSubmit, setError, clearErrors, formState } = useForm<Values>({ defaultValues: initialValues(form, block.values) });
    const [asking, setAsking] = useState<Values | null>(null);

    const mutation = useMutation({
        mutationFn: (values: Values) => runPageForm(path, slug, block.name!, values),
        onSuccess: async (res) => {
            setAsking(null);
            const { redirect } = res;
            if (res.reveal) reveal(res.reveal, res.message, redirect ? () => window.location.assign(redirect) : undefined);
            else if (redirect) {
                window.location.assign(redirect);
                return;
            } else notify(res.message || t.pageDone);
            // The page's tables and numbers may have changed.
            await queries.invalidateQueries({ queryKey: ['page', slug] });
        },
        onError: (error) => {
            setAsking(null);
            if (error instanceof ApiError && error.status === 422) {
                for (const [name, errs] of Object.entries(error.errors)) {
                    setError(name, { type: errs[0].rule, message: t.rule(errs[0].rule, errs[0].value) });
                }
            }
        },
    });
    const failed = mutation.error && !(mutation.error instanceof ApiError && mutation.error.onFields) ? mutation.error : undefined;
    // A form that asks first checks its required fields before asking, so
    // the question is not followed by "fill this in".
    const submit = handleSubmit((v) => {
        if (!block.confirm) return mutation.mutate(v);
        clearErrors();
        const missing = missingRequired(form, form, v, false);
        for (const f of missing) setError(f.name, { type: 'required', message: t.rule('required') });
        if (missing.length > 0) return document.getElementById(`field-${missing[0].name}`)?.focus();
        setAsking(v);
    });
    const button = block.submit || block.label || t.run;

    return (
        <Card block={block}>
            <form noValidate onSubmit={submit} className={block.label || block.description ? 'border-t border-line' : ''}>
                <ErrorBanner errors={Object.keys(formState.errors).length} submits={formState.submitCount} />
                {failed && <p role="alert" className="border-b border-line bg-danger-soft px-5 py-3 text-sm text-danger">{failed.message}</p>}
                {sectionsOf(form).map((section, i) => (
                    <section key={i} className={i > 0 ? 'border-t border-line' : ''}>
                        {section.title && (
                            <header className="px-5 pt-5">
                                <h3 className="text-sm font-semibold tracking-tight">{section.title}</h3>
                                {section.help && <p className="mt-0.5 text-sm text-ink-muted">{section.help}</p>}
                            </header>
                        )}
                        <div className={gridClass(section)}>
                            {section.fields.map((field) => (
                                <ShownWhen key={field.name} control={control} field={field} conditions={conditionsOf(field, form)} className={cellClass(field, section)}>
                                    <Controller
                                        name={field.name}
                                        control={control}
                                        render={({ field: input, fieldState }) => (
                                            <FieldRow field={field} error={fieldState.error?.message} editing={false}>
                                                {(row) => (
                                                    <FieldInput
                                                        {...row}
                                                        field={field}
                                                        value={input.value}
                                                        onChange={input.onChange}
                                                        onBlur={input.onBlur}
                                                        invalid={!!fieldState.error}
                                                        path={path}
                                                        slug={`page-${slug}`}
                                                        optionsFrom={pageFormURL(path, slug, block.name ?? '')}
                                                    />
                                                )}
                                            </FieldRow>
                                        )}
                                    />
                                </ShownWhen>
                            ))}
                        </div>
                    </section>
                ))}
                <footer className={`flex justify-end px-5 py-3 ${form.length > 0 ? 'border-t border-line' : ''}`}>
                    <button
                        type="submit"
                        disabled={mutation.isPending}
                        className="inline-flex h-9 items-center gap-2 rounded-md bg-ink px-4 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60"
                    >
                        {mutation.isPending && <LoaderCircle className="size-4 animate-spin" />}
                        {button}
                    </button>
                </footer>
            </form>
            <ConfirmDialog
                open={asking !== null}
                title={block.confirm === 'default' ? t.confirmHeaderAction(button) : (block.confirm ?? '')}
                confirmLabel={button}
                busy={mutation.isPending}
                onCancel={() => setAsking(null)}
                onConfirm={() => asking && mutation.mutate(asking)}
            />
        </Card>
    );
}
