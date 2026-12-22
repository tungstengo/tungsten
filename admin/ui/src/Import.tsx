// CSV import: pick a file, see what the server would do with it (a dry run:
// which columns it matched, which rows break which rules), then import.
// The server writes all rows or none.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { CircleCheck, FileUp, LoaderCircle, TriangleAlert, Upload, X } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';

import { importFile, importTemplateURL, type ResourceSchema } from './api';
import { t } from './i18n';

export function ImportButton({ path, resource, notify }: { path: string; resource: ResourceSchema; notify: (msg: string) => void }) {
    const [open, setOpen] = useState(false);
    return (
        <>
            <button
                type="button"
                onClick={() => setOpen(true)}
                className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line-strong bg-surface px-2.5 text-[13px] text-ink-muted hover:bg-surface-sunken hover:text-ink"
            >
                <Upload className="size-3.5" />
                {t.importCSV}
            </button>
            {open && <ImportDialog path={path} resource={resource} notify={notify} onClose={() => setOpen(false)} />}
        </>
    );
}

function ImportDialog({ path, resource, notify, onClose }: { path: string; resource: ResourceSchema; notify: (msg: string) => void; onClose: () => void }) {
    const ref = useRef<HTMLDialogElement>(null);
    const picker = useRef<HTMLInputElement>(null);
    const queries = useQueryClient();
    const [file, setFile] = useState<File>();
    const [dragging, setDragging] = useState(false);
    useEffect(() => ref.current?.showModal(), []);

    const check = useMutation({ mutationFn: (f: File) => importFile(path, resource.slug, f, true) });
    const run = useMutation({
        mutationFn: (f: File) => importFile(path, resource.slug, f, false),
        onSuccess: async (res) => {
            if (!res.ok) return;
            await queries.invalidateQueries({ queryKey: ['list', resource.slug] });
            await queries.invalidateQueries({ queryKey: ['dashboard'] });
            await queries.invalidateQueries({ queryKey: ['activity'] });
            notify(t.imported(res.result.imported));
            onClose();
        },
    });

    const pick = (f?: File) => {
        if (!f) return;
        setFile(f);
        run.reset();
        check.mutate(f);
    };
    const report = run.data ?? check.data;
    const result = report?.result;
    const fileError = report && !report.ok && report.fileError;
    const busy = check.isPending || run.isPending;
    const failed = check.error ?? run.error;
    const label = (name: string) => resource.form.find((f) => f.name === name)?.label ?? name;
    const ready = !!file && !!result && report.ok && result.rows > 0 && !busy;
    const id = useId();

    return (
        <dialog
            ref={ref}
            aria-labelledby={`${id}-title`}
            aria-describedby={`${id}-intro`}
            onCancel={(e) => {
                e.preventDefault();
                if (!busy) onClose();
            }}
            className="m-auto w-[min(36rem,calc(100%-2rem))] rounded-lg border border-line bg-surface p-0 text-ink shadow-pop animate-pop"
        >
            <header className="flex items-start justify-between gap-4 border-b border-line px-5 py-4">
                <div>
                    <h2 id={`${id}-title`} className="text-base font-semibold">{t.importTitle(resource.label)}</h2>
                    <p id={`${id}-intro`} className="mt-0.5 text-sm text-ink-muted">
                        {t.importIntro}{' '}
                        <a href={importTemplateURL(path, resource.slug)} download className="text-accent underline underline-offset-2">{t.importTemplate}</a>
                    </p>
                </div>
                <button type="button" aria-label={t.close} onClick={onClose} disabled={busy} className="grid size-8 shrink-0 place-items-center rounded-md text-ink-faint hover:bg-surface-sunken hover:text-ink">
                    <X className="size-4" />
                </button>
            </header>

            <div className="flex flex-col gap-4 p-5">
                <div
                    onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
                    onDragLeave={() => setDragging(false)}
                    onDrop={(e) => { e.preventDefault(); setDragging(false); pick(e.dataTransfer.files[0]); }}
                    className={`flex items-center gap-3 rounded-md border border-dashed px-4 py-3 text-sm ${dragging ? 'border-accent bg-accent-soft' : 'border-line-strong'}`}
                >
                    <FileUp className="size-5 shrink-0 text-ink-faint" />
                    <span className="min-w-0 flex-1 truncate text-ink-muted">{file ? file.name : t.importDrop}</span>
                    <button type="button" onClick={() => picker.current?.click()} disabled={busy} className="h-8 shrink-0 rounded-md border border-line-strong bg-surface px-2.5 text-[13px] hover:bg-surface-sunken">
                        {file ? t.change : t.chooseFile}
                    </button>
                    <input ref={picker} type="file" accept=".csv,text/csv" className="sr-only" tabIndex={-1} aria-hidden="true" onChange={(e) => { pick(e.target.files?.[0]); e.target.value = ''; }} />
                </div>

                {busy && (
                    <p className="flex items-center gap-2 text-sm text-ink-muted"><LoaderCircle className="size-4 animate-spin" />{run.isPending ? t.importing : t.importChecking}</p>
                )}
                {failed && <p role="alert" className="text-sm text-danger">{failed.message}</p>}
                {fileError && <p role="alert" className="flex items-center gap-2 text-sm text-danger"><TriangleAlert className="size-4" />{fileError}</p>}

                {result && !busy && !fileError && (
                    <>
                        <div className="flex flex-col gap-1.5 text-sm">
                            <p>
                                <span className="font-medium">{t.importRows(result.rows)}</span>
                                {report.ok ? (
                                    <span className="ms-2 inline-flex items-center gap-1 text-positive"><CircleCheck className="size-4" />{t.importValid}</span>
                                ) : (
                                    <span className="ms-2 inline-flex items-center gap-1 text-danger"><TriangleAlert className="size-4" />{t.importInvalid(result.errors.length + (result.more ?? 0))}</span>
                                )}
                            </p>
                            <p className="flex flex-wrap items-center gap-1 text-ink-muted">
                                {t.importColumns}
                                {result.columns.map((c) => <span key={c} className="rounded bg-surface-sunken px-1.5 py-0.5 text-xs text-ink">{label(c)}</span>)}
                            </p>
                            {result.ignored.length > 0 && (
                                <p className="flex flex-wrap items-center gap-1 text-ink-muted">
                                    {t.importIgnored}
                                    {result.ignored.map((c) => <span key={c} className="rounded border border-dashed border-line-strong px-1.5 py-0.5 text-xs">{c}</span>)}
                                </p>
                            )}
                        </div>
                        {result.errors.length > 0 && (
                            <div className="max-h-60 overflow-auto rounded-md border border-line">
                                <table className="adm-table w-full text-start text-[13px]">
                                    <thead className="sticky top-0 bg-surface-sunken text-xs text-ink-muted">
                                        <tr><th className="px-3 py-1.5 text-start font-medium">{t.importLine}</th><th className="px-3 py-1.5 text-start font-medium">{t.importField}</th><th className="px-3 py-1.5 text-start font-medium">{t.importProblem}</th></tr>
                                    </thead>
                                    <tbody>
                                        {result.errors.map((e, i) => (
                                            <tr key={i} className="border-t border-line">
                                                <td className="px-3 py-1.5 tabular-nums text-ink-muted">{e.line}</td>
                                                <td className="px-3 py-1.5">{label(e.field)}</td>
                                                <td className="px-3 py-1.5">{t.rule(e.rule, e.value)}</td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                                {!!result.more && <p className="border-t border-line px-3 py-1.5 text-xs text-ink-muted">{t.importMore(result.more)}</p>}
                            </div>
                        )}
                    </>
                )}
            </div>

            <footer className="flex items-center justify-between gap-2 border-t border-line px-5 py-3">
                <p className="text-xs text-ink-faint">{t.importAllOrNothing}</p>
                <div className="flex gap-2">
                    <button type="button" onClick={onClose} disabled={busy} className="h-9 rounded-md px-3 text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink">{t.cancel}</button>
                    <button
                        type="button"
                        disabled={!ready}
                        onClick={() => file && run.mutate(file)}
                        className="inline-flex h-9 items-center gap-2 rounded-md bg-ink px-3.5 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-40"
                    >
                        {run.isPending && <LoaderCircle className="size-4 animate-spin" />}
                        {result && report?.ok ? t.importRun(result.rows) : t.importCSV}
                    </button>
                </div>
            </footer>
        </dialog>
    );
}

