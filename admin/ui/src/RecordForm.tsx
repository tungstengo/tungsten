import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, ChevronLeft, ChevronRight, LoaderCircle, TriangleAlert } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { Controller, useForm, useFormState, useWatch, type Control, type UseFormGetFieldState, type UseFormReturn, type UseFormSetValue } from 'react-hook-form';

import { Centered, ErrorState } from './App';
import { ApiError, createRecord, deleteRecord, fetchRecord, updateRecord, type FieldSpec, type ResourceSchema } from './api';
import { changedFields } from './changed';
import { momentOf } from './clock';
import { conditionsOf, holds, type Condition } from './conditions';
import { Breadcrumbs, type Crumb } from './Breadcrumbs';
import { ConfirmDialog } from './ConfirmDialog';
import { FieldInput, type InputProps } from './fields';
import { pairsOf } from './fields-extra';
import { slugify } from './letters';
import { repeaterItems, RepeaterInput } from './fields-repeater';
import { locale, t } from './i18n';
import { ErrorBanner } from './ErrorBanner';
import { useHeld } from './held';
import { setContentLocale, textOf, useContentLocale } from './contentLocale';
import { PageTitle } from './PageTitle';
import { parentIn, type ParentRef } from './parent';
import { afterWrite } from './refresh';
import { mayLeave, setLeaveGuard, useUnsavedGuard } from './router';
import { UploadForm, useUploading, useUploadKey } from './uploads';

interface Props {
    path: string;
    resource: ResourceSchema;
    // undefined when creating.
    id?: string;
    navigate: (to: string) => void;
    notify: (message: string, failed?: boolean) => void;
    // embedded shows the form inside a dialog (a related record opened from
    // its parent's page): it starts with the parent picked and, saved,
    // deleted or cancelled, calls back instead of navigating.
    embedded?: Embedded;
}

export interface Embedded {
    parent: ParentRef;
    onDone: () => void;
    onCancel: () => void;
}

export type Values = Record<string, unknown>;

// back is where the form returns after saving or cancelling: a ?back= link
// inside the panel (e.g. the parent page that opened it), else the record.
function backURL(path: string, fallback: string): string {
    const back = new URLSearchParams(window.location.search).get('back');
    return back && back.startsWith(`${path}/`) && !back.startsWith('//') ? back : fallback;
}

// prefill reads ?field=value for a new record, e.g. the parent's id when the
// form was opened from a relation list.
function prefill(form: FieldSpec[]): Record<string, unknown> {
    const q = new URLSearchParams(window.location.search);
    const out: Record<string, unknown> = {};
    for (const f of form) {
        const v = q.get(f.name);
        if (v !== null && !isMarker(f) && f.type !== 'password' && f.type !== 'file' && f.type !== 'belongs_to_many') out[f.name] = f.type === 'toggle' ? v === '1' || v === 'true' : f.type === 'datetime' ? momentOf(v) : v;
    }
    return out;
}

export function RecordForm({ path, resource, id, navigate, notify, embedded }: Props) {
    const editing = id !== undefined;
    const record = useQuery({
        queryKey: ['record', resource.slug, id],
        queryFn: () => fetchRecord(path, resource.slug, id!),
        enabled: editing,
    });
    const { data, typed, setTyped } = useHeld(record.data);
    const formId = useId();

    if (editing && record.isPending) {
        return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    }
    if (editing && record.isError && !typed) {
        return <ErrorState error={record.error} onRetry={() => record.refetch()} />;
    }

    return (
        <UploadForm.Provider value={formId}>
            <Editor
                key={id ? `${id}@${data?.version ?? ''}` : 'new'}
                path={path}
                resource={resource}
                id={id}
                initial={editing ? initialValues(resource.form, data?.data) : { ...initialValues(resource.form, defaultsOf(resource.form)), ...(embedded ? { [embedded.parent.foreignKey]: embedded.parent.id } : prefill(resource.form)) }}
                labels={data?.labels ?? {}}
                version={data?.version}
                choices={data?.choices ?? {}}
                urls={data?.urls ?? {}}
                title={editing ? titleOf(resource, data?.data) : resource.singular ? t.create(resource.singular) : t.newRecord}
                recordTitle={editing ? titleOf(resource, data?.data) : undefined}
                onTyped={setTyped}
                navigate={navigate}
                notify={notify}
                embedded={embedded}
            />
        </UploadForm.Provider>
    );
}

function Editor({ path, resource, initial, title, recordTitle, onTyped, navigate, notify, embedded, ...opened }: Props & {
    initial: Values;
    version?: string;
    labels: Record<string, string>;
    choices: Record<string, { value: unknown; label: string }[]>;
    urls: Record<string, string>;
    title: string;
    recordTitle?: string;
    onTyped: (typed: boolean) => void;
}) {
    const queries = useQueryClient();
    // kept is the record as it was stored by a save after which the form
    // stayed open. A new record has an id from then on, and is edited.
    const [kept, setKept] = useState<Pick<typeof opened, 'id' | 'version' | 'labels' | 'choices' | 'urls'>>();
    const { id, version, labels, choices, urls } = kept ?? opened;
    const listURL = `${path}/r/${resource.slug}`;
    const detailURL = id ? `${listURL}/${id}` : undefined;
    const returnTo = backURL(path, detailURL ?? listURL);
    const [confirming, setConfirming] = useState(false);
    const held = useForm<Values>({ defaultValues: initial });
    const { control, setError, clearErrors, setValue, getValues, getFieldState, reset, formState } = held;
    const layout = layoutOf(resource.form.filter((f) => !f.only || f.only === (id ? 'edit' : 'create')));
    const [active, setActive] = useState(0);
    const groupOf = (name: string) => layout.groups.findIndex((g) => g.sections.some((s) => s.fields.some((f) => f.name === name)));
    const lastStep = layout.kind !== 'steps' || active === layout.groups.length - 1;

    // keepOpen goes on from the record as it is stored now, with what was typed
    // after sent still to be saved.
    const keepOpen = async (stored: string, sent: Values) => {
        const now = await queries
            .fetchQuery({ queryKey: ['record', resource.slug, stored], queryFn: () => fetchRecord(path, resource.slug, stored) })
            .catch(() => undefined);
        const typed = getValues();
        const since = changedFields(sent, typed);
        setLeaveGuard(() => window.confirm(t.leaveUnsaved));
        // The record's names and addresses are not those of what was picked
        // since, whose field knows its own and keeps it while none arrives.
        const asBefore = (names: Record<string, string>) => Object.fromEntries(since.map((name) => [name, names[name]]));
        setKept({
            id: stored,
            version: now?.version ?? version,
            labels: { ...(now?.labels ?? labels), ...asBefore(labels) },
            choices: now?.choices ?? choices,
            urls: { ...(now?.urls ?? urls), ...asBefore(urls) },
        });
        reset(now ? initialValues(resource.form, now.data) : sent);
        // By a reset too, as setValue leaves a Repeater's rows as they were.
        reset({ ...getValues(), ...Object.fromEntries(since.map((name) => [name, typed[name]])) }, { keepDefaultValues: true });
    };

    // round counts the times that the fields of a form which stays open have
    // begun again, without what they know of a value given up.
    const [round, setRound] = useState(0);
    const [conflict, setConflict] = useState<{ by?: string; at?: string; values: Values }>();
    const uploadKey = useUploadKey();
    const [left, setLeft] = useState(false);
    const save = useMutation({
        // An edit sends the version it loaded, unless the user chose to overwrite.
        mutationFn: ({ values, force }: { values: Values; force?: boolean }) => {
            if (!id) return createRecord(path, resource.slug, values, embedded?.parent ?? parentIn(window.location.search));
            const sent = { ...values, _changed: changedFields(formState.defaultValues, values) };
            return updateRecord(path, resource.slug, id, version && !force ? { ...sent, _version: version } : sent);
        },
        onSuccess: async (saved, { values }) => {
            // The form can be typed in while the answer is on its way, and that
            // is not in the record.
            const typedSince = () => changedFields(values, getValues()).length > 0 || queries.isMutating({ mutationKey: uploadKey }) > 0;
            setLeaveGuard(() => !typedSince() || window.confirm(t.leaveUnsaved));
            await afterWrite(queries);
            const missed = typedSince();
            if (missed) notify(t.savedBefore, true);
            if (missed && resource.can.update) return keepOpen(id ?? String(saved.id), values);
            setLeft(true);
            setLeaveGuard(null);
            if (!missed) notify(id ? t.saved : t.created);
            // A new record opens on its own page unless the form was opened from elsewhere.
            if (embedded) return embedded.onDone();
            navigate(id || returnTo !== listURL ? returnTo : `${listURL}/${saved.id}`);
        },
        onError: (error, sent) => {
            if (error instanceof ApiError && error.status === 409) {
                setConflict({ by: error.data.changed_by as string | undefined, at: error.data.changed_at as string | undefined, values: sent.values });
                return;
            }
            if (error instanceof ApiError && error.status === 422) {
                const [first] = showRefused(error, resource.form, setError);
                if (first && layout.kind !== 'none' && groupOf(first) >= 0) setActive(groupOf(first));
            }
        },
    });

    const remove = useMutation({
        mutationFn: () => deleteRecord(path, resource.slug, id!),
        onSuccess: async () => {
            await afterWrite(queries, { gone: true });
            notify(resource.soft_deletes ? t.trashedMany(1) : t.deleted);
            setLeaveGuard(null);
            if (embedded) return embedded.onDone();
            navigate(listURL);
        },
    });

    const failed = save.error && !(save.error instanceof ApiError && (save.error.onFields || save.error.status === 409)) ? save.error : remove.error;

    const uploading = useUploading();
    const dirty = (formState.isDirty || uploading) && !left && !remove.isSuccess;
    useUnsavedGuard(dirty);
    useEffect(() => onTyped(dirty), [dirty, onTyped]);
    const go = (to: string) => (e: React.MouseEvent) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        e.preventDefault();
        navigate(to);
    };
    // In a dialog, Cancel closes it, asking first if there are changes.
    const back = embedded
        ? (e: React.MouseEvent) => {
              e.preventDefault();
              if (!mayLeave()) return;
              setLeaveGuard(null);
              embedded.onCancel();
          }
        : go(returnTo);

    // nextStep checks the current step's required fields (those shown), then
    // opens the next one; the server checks every rule again on save.
    const nextStep = () => {
        const values = getValues();
        const fields = layout.groups[active].sections.flatMap((sec) => sec.fields);
        clearErrors(fields.map((f) => f.name));
        const missing = missingRequired(fields, resource.form, values, !!id);
        for (const f of missing) setError(f.name, { type: 'required', message: t.rule('required') });
        if (missing.length > 0) {
            document.getElementById(`field-${missing[0].name}`)?.focus();
            return;
        }
        setActive(active + 1);
        document.querySelector('form')?.scrollIntoView({ block: 'start', behavior: 'smooth' });
    };
    const crumbs: Crumb[] = [{ label: resource.label, href: listURL }];
    if (recordTitle && detailURL) crumbs.push({ label: recordTitle, href: detailURL });
    crumbs.push({ label: id ? t.edit : title });

    return (
        <div className={embedded ? '' : 'relative min-h-0 flex-1 overflow-auto'}>
            <div className={embedded ? '' : `mx-auto px-8 pt-6 pb-16 max-md:px-4 ${resource.form.some((f) => (f.columns ?? 0) >= 3) ? 'max-w-4xl' : resource.form.some((f) => f.width === 'half' || f.columns === 2) ? 'max-w-3xl' : 'max-w-2xl'}`}>
                {!embedded && <Breadcrumbs items={crumbs} go={go} />}
                {!embedded && (
                    <div className="mt-3 mb-6 flex flex-wrap items-center justify-between gap-3">
                        <PageTitle>{title}</PageTitle>
                        <ContentLanguage form={resource.form} />
                    </div>
                )}

                <form noValidate onSubmit={lastStep ? submitting(held, (values) => save.mutate({ values })) : (e) => { e.preventDefault(); nextStep(); }} className={embedded ? '' : 'adm-card rounded-xl border border-line bg-surface shadow-card'}>
                    <ErrorBanner errors={Object.keys(formState.errors).length} submits={formState.submitCount} />
                    {failed && (
                        <FormFailed message={failed.message} />
                    )}
                    {embedded && <ContentLanguage form={resource.form} className="justify-end px-5 pt-4" />}

                    {layout.kind === 'tabs' && (
                        <div role="tablist" aria-label={title} className="flex gap-1 overflow-x-auto border-b border-line px-3 [scrollbar-width:none]">
                            {layout.groups.map((g, i) => {
                                const errors = Object.keys(formState.errors).filter((n) => groupOf(n) === i).length;
                                return (
                                    <button
                                        key={i}
                                        type="button"
                                        role="tab"
                                        id={`form-tab-${i}`}
                                        aria-selected={i === active}
                                        aria-controls={`form-group-${i}`}
                                        onClick={() => setActive(i)}
                                        className={`-mb-px inline-flex h-11 shrink-0 items-center gap-1.5 border-b-2 px-3 text-sm whitespace-nowrap transition-colors ${
                                            i === active ? 'border-ink font-medium text-ink' : 'border-transparent text-ink-muted hover:border-line-strong hover:text-ink'
                                        }`}
                                    >
                                        {g.title}
                                        {errors > 0 && <span className="rounded-full bg-danger px-1.5 text-xs font-medium text-on-danger tabular-nums" aria-label={t.tabErrors(errors)}>{errors}</span>}
                                    </button>
                                );
                            })}
                        </div>
                    )}
                    {layout.kind === 'steps' && (
                        <ol aria-label={title} className="flex flex-wrap items-center gap-2 border-b border-line px-5 py-3.5">
                            {layout.groups.map((g, i) => {
                                const errors = Object.keys(formState.errors).some((n) => groupOf(n) === i);
                                const state = i === active ? 'current' : i < active ? 'done' : 'next';
                                return (
                                    <li key={i} className="flex items-center gap-2" aria-current={state === 'current' ? 'step' : undefined}>
                                        {i > 0 && <span aria-hidden className={`h-px w-6 ${i <= active ? 'bg-ink' : 'bg-line-strong'}`} />}
                                        <button
                                            type="button"
                                            disabled={i > active}
                                            onClick={() => setActive(i)}
                                            className="flex items-center gap-2 rounded-md text-sm disabled:cursor-default"
                                        >
                                            <span className={`grid size-6 place-items-center rounded-full text-xs font-semibold tabular-nums ${
                                                errors ? 'bg-danger text-on-danger' : state === 'current' ? 'bg-ink text-canvas' : state === 'done' ? 'bg-accent text-on-accent' : 'border border-line-strong text-ink-faint'
                                            }`}>
                                                {state === 'done' && !errors ? <Check className="size-3.5" strokeWidth={3} /> : i + 1}
                                            </span>
                                            <span className={state === 'current' ? 'font-medium text-ink' : 'text-ink-muted'}>{g.title}</span>
                                        </button>
                                    </li>
                                );
                            })}
                        </ol>
                    )}

                    {layout.groups.map((group, gi) => (
                        <div
                            key={gi}
                            id={`form-group-${gi}`}
                            role={layout.kind === 'tabs' ? 'tabpanel' : undefined}
                            aria-labelledby={layout.kind === 'tabs' ? `form-tab-${gi}` : undefined}
                            hidden={layout.kind !== 'none' && gi !== active}
                        >
                            {group.sections.map((section, i) => (
                                <section key={i} className={i > 0 ? 'border-t border-line' : ''}>
                                    {section.title && (
                                        <header className="px-5 pt-5">
                                            <h2 className="text-[15px] font-semibold tracking-tight">{section.title}</h2>
                                            {section.help && <p className="mt-0.5 text-sm text-ink-muted">{section.help}</p>}
                                        </header>
                                    )}
                                    <div className={gridClass(section)}>
                                        {section.fields.map((field) => (
                                            <FormField
                                                key={`${field.name}@${round}`}
                                                control={control}
                                                field={field}
                                                conditions={conditionsOf(field, resource.form)}
                                                className={cellClass(field, section)}
                                                editing={!!id}
                                                path={path}
                                                slug={resource.slug}
                                                input={{ label: labels[field.name], choices: choices[field.name], fileURL: urls[field.name], urls }}
                                            >
                                                {field.type === 'slug' && field.from && !id && <SlugSync control={control} setValue={setValue} getFieldState={getFieldState} name={field.name} from={field.from} />}
                                            </FormField>
                                        ))}
                                    </div>
                                </section>
                            ))}
                        </div>
                    ))}

                    <footer className="flex items-center justify-between gap-3 border-t border-line px-5 py-3">
                        <div>
                            {id && resource.can.delete && (
                                <button
                                    type="button"
                                    onClick={() => setConfirming(true)}
                                    className="h-9 rounded-md px-3 text-sm font-medium text-danger hover:bg-danger-soft"
                                >
                                    {t.remove}
                                </button>
                            )}
                        </div>
                        <div className="flex items-center gap-2">
                            {layout.kind === 'steps' && active > 0 ? (
                                <button type="button" onClick={() => setActive(active - 1)} className="inline-flex h-9 items-center gap-1 rounded-md px-3 text-sm font-medium text-ink-muted hover:bg-surface-sunken hover:text-ink">
                                    <ChevronLeft className="size-4 rtl:-scale-x-100" />
                                    {t.stepBack}
                                </button>
                            ) : (
                                <a href={returnTo} onClick={back} className="inline-flex h-9 items-center rounded-md px-3 text-sm font-medium text-ink-muted hover:bg-surface-sunken hover:text-ink">
                                    {t.cancel}
                                </a>
                            )}
                            {!lastStep && (
                                <button
                                    type="submit"
                                    className="inline-flex h-9 items-center gap-1 rounded-md bg-ink pe-3 ps-4 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90"
                                >
                                    {t.stepNext}
                                    <ChevronRight className="size-4 rtl:-scale-x-100" />
                                </button>
                            )}
                            <button
                                hidden={!lastStep}
                                type="submit"
                                disabled={save.isPending || uploading}
                                className="inline-flex h-9 items-center gap-2 rounded-md bg-ink px-4 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60"
                            >
                                {(save.isPending || uploading) && <LoaderCircle className="size-4 animate-spin" />}
                                {uploading ? t.uploading : save.isPending ? t.saving : t.save}
                            </button>
                        </div>
                    </footer>
                </form>
            </div>

            {conflict && (
                <ConflictDialog
                    by={conflict.by}
                    at={conflict.at}
                    busy={save.isPending}
                    onReload={async () => {
                        setLeaveGuard(null);
                        setConflict(undefined);
                        await queries.invalidateQueries({ queryKey: ['record', resource.slug, id] });
                        // The form of a new record does not begin again with its id.
                        if (!opened.id) {
                            await keepOpen(id!, getValues());
                            return setRound(round + 1);
                        }
                        // Their version, no longer the one typed into: the form begins again with it.
                        onTyped(false);
                    }}
                    onOverwrite={() => {
                        const values = conflict.values;
                        setConflict(undefined);
                        save.mutate({ values, force: true });
                    }}
                    onCancel={() => setConflict(undefined)}
                />
            )}

            <ConfirmDialog
                open={confirming}
                title={resource.soft_deletes ? t.confirmTrashMany(1) : t.confirmDeleteTitle}
                body={resource.soft_deletes ? t.confirmTrashBody : t.confirmDeleteBody}
                confirmLabel={t.remove}
                busyLabel={t.removing}
                destructive
                busy={remove.isPending}
                error={remove.error?.message}
                onCancel={() => {
                    setConfirming(false);
                    remove.reset();
                }}
                onConfirm={() => remove.mutate()}
            />
        </div>
    );
}

const ago = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });

function sinceText(iso?: string): string {
    if (!iso) return t.justNow;
    const minutes = Math.round((new Date(iso).getTime() - Date.now()) / 60000);
    return Math.abs(minutes) < 1 ? t.justNow : Math.abs(minutes) < 60 ? ago.format(minutes, 'minute') : ago.format(Math.round(minutes / 60), 'hour');
}

// ConflictDialog is shown when a save was refused because the record
// changed after the form opened: load the other version, or overwrite it.
function ConflictDialog({ by, at, busy, onReload, onOverwrite, onCancel }: {
    by?: string;
    at?: string;
    busy: boolean;
    onReload: () => void;
    onOverwrite: () => void;
    onCancel: () => void;
}) {
    const ref = useRef<HTMLDialogElement>(null);
    const id = useId();
    useEffect(() => ref.current?.showModal(), []);
    return (
        <dialog
            ref={ref}
            aria-labelledby={`${id}-title`}
            aria-describedby={`${id}-body`}
            onCancel={(e) => { e.preventDefault(); onCancel(); }}
            className="m-auto w-[min(28rem,calc(100%-2rem))] rounded-lg border border-line bg-surface p-0 text-ink shadow-pop animate-pop"
        >
            <div className="flex gap-3 p-5">
                <TriangleAlert className="mt-0.5 size-5 shrink-0 text-warning" />
                <div>
                    <h2 id={`${id}-title`} className="text-base font-semibold">{t.conflictTitle}</h2>
                    <p id={`${id}-body`} className="mt-1 text-sm text-ink-muted">{t.conflictBody(by, sinceText(at))}</p>
                </div>
            </div>
            <div className="flex flex-wrap justify-end gap-2 border-t border-line px-5 py-3">
                <button type="button" onClick={onCancel} className="h-9 rounded-md px-3 text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink">{t.cancel}</button>
                <button type="button" onClick={onOverwrite} disabled={busy} className="h-9 rounded-md border border-line-strong px-3 text-sm hover:bg-surface-sunken">{t.conflictOverwrite}</button>
                <button type="button" onClick={onReload} className="h-9 rounded-md bg-ink px-3.5 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90">{t.conflictReload}</button>
            </div>
        </dialog>
    );
}

interface Section {
    title?: string;
    help?: string;
    columns?: number;
    fields: FieldSpec[];
}

interface Group {
    title?: string;
    sections: Section[];
}

// showRefused marks the fields that the server refused and goes to the first of
// them, which a long form may have out of sight above its button. Every form
// shows its errors with it. It returns the fields, in the form's order; root is
// the form, where another on the page may have a field of the same name.
export function showRefused(error: ApiError, form: FieldSpec[], setError: UseFormReturn<Values>['setError'], root: ParentNode | null = document): string[] {
    for (const [name, errs] of Object.entries(error.errors)) {
        setError(name, { type: errs[0].rule, message: t.rule(errs[0].rule, errs[0].value) });
    }
    const names = inOrder(Object.keys(error.errors), form);
    // Once a tab or step with the error shows, and a question asked before the
    // form was sent has given the focus back.
    setTimeout(() => requestAnimationFrame(() => {
        for (const name of names) {
            const el = fieldIn(root, name) ?? fieldIn(root, name.split('.')[0]);
            if (!el) continue;
            el.scrollIntoView({ block: 'center', behavior: 'smooth' });
            el.focus({ preventScroll: true });
            return;
        }
    }), 30);
    return names.map((name) => name.split('.')[0]);
}

// fieldIn is the input of a field. Controlled inputs give react-hook-form no
// ref to focus.
export const fieldIn = (root: ParentNode | null, name: string) => root?.querySelector<HTMLElement>(`#${CSS.escape(`field-${name}`)}`);

// inOrder puts the names of fields in the order they have on the form: by field,
// then, inside a Repeater, by item and sub-field. Those it does not show are
// left out.
function inOrder(names: string[], form: FieldSpec[]): string[] {
    const rank = (name: string): number[] => {
        const [top, item, sub] = name.split('.');
        const f = form.findIndex((x) => x.name === top);
        const subs = form[f]?.fields ?? [];
        return [f, item === undefined ? -1 : Number(item), sub === undefined ? -1 : subs.findIndex((x) => x.name === sub)];
    };
    const shown = names.filter((name) => form.some((f) => f.name === name.split('.')[0] && f.type !== 'hidden'));
    return shown.sort((a, b) => {
        const ra = rank(a), rb = rank(b);
        return ra[0] - rb[0] || ra[1] - rb[1] || ra[2] - rb[2];
    });
}

// repeaterError is the message for a Repeater as a whole (too many items,
// required); errors inside its items show under their inputs.
function repeaterError(error: unknown): string | undefined {
    const e = error as { message?: string; root?: { message?: string } } | undefined;
    return e?.message ?? e?.root?.message;
}

// isMarker tells layout markers (Section, Tab, Step) from fields.
export function isMarker(f: FieldSpec): boolean {
    return f.type === 'section' || f.type === 'tab' || f.type === 'step';
}

// layoutOf groups the form by its Tab or Step markers, then each group by
// its Sections. A form without either is one untitled group.
function layoutOf(form: FieldSpec[]): { kind: 'none' | 'tabs' | 'steps'; groups: Group[] } {
    const marker = form.find((f) => f.type === 'tab' || f.type === 'step');
    if (!marker) return { kind: 'none', groups: [{ sections: sectionsOf(form) }] };
    const groups: { title: string; fields: FieldSpec[] }[] = [];
    for (const f of form) {
        if (f.type === marker.type) groups.push({ title: f.label, fields: [] });
        else if (groups.length > 0) groups[groups.length - 1].fields.push(f);
    }
    return {
        kind: marker.type === 'tab' ? 'tabs' : 'steps',
        groups: groups.map((g) => ({ title: g.title, sections: sectionsOf(g.fields) })).filter((g) => g.sections.length > 0),
    };
}

// Tailwind needs whole class names, so the grids are spelled out.
const gridCols: Record<number, string> = { 1: '', 2: 'sm:grid-cols-2', 3: 'sm:grid-cols-2 lg:grid-cols-3', 4: 'sm:grid-cols-2 lg:grid-cols-4' };
const spanCols: Record<number, string> = { 1: '', 2: 'sm:col-span-2', 3: 'sm:col-span-2 lg:col-span-3', 4: 'col-span-full' };

// gridClass lays out a section: two columns by default (Half fields share a
// row), or the Columns it asks for.
export function gridClass(section: { columns?: number }): string {
    return `grid grid-cols-1 gap-x-4 gap-y-5 p-5 ${gridCols[section.columns ?? 2] ?? gridCols[2]}`;
}

// cellClass sizes a field in its section's grid: its Span, else one column
// when Half or in a section with Columns, else the whole row.
export function cellClass(field: FieldSpec, section: { columns?: number }): string {
    if (field.span) return `min-w-0 ${spanCols[field.span] ?? ''}`;
    if (field.width === 'half' || (section.columns ?? 0) > 0) return 'min-w-0';
    return 'col-span-full min-w-0';
}

// sectionsOf groups the form by its Section markers; fields before the
// first marker form an untitled section.
export function sectionsOf(form: FieldSpec[]): Section[] {
    const out: Section[] = [{ fields: [] }];
    for (const f of form) {
        if (f.type === 'section') out.push({ title: f.label, help: f.help, columns: f.columns, fields: [] });
        else if (!isMarker(f) && f.type !== 'hidden') out[out.length - 1].fields.push(f);
    }
    return out.filter((s) => s.fields.length > 0);
}

// SlugSync fills a new record's slug from its source field until the user
// edits the slug themself.
function SlugSync({ control, setValue, getFieldState, name, from }: {
    control: Control<Values>;
    setValue: UseFormSetValue<Values>;
    getFieldState: UseFormGetFieldState<Values>;
    name: string;
    from: string;
}) {
    const source = useWatch({ control, name: from });
    useEffect(() => {
        if (!getFieldState(name).isDirty) setValue(name, slugify(String(source ?? '')));
    }, [source, name, setValue, getFieldState]);
    return null;
}

// showItself brings an element into view as it appears.
const showItself = (el: HTMLElement | null) => el?.scrollIntoView({ block: 'center' });

// FormFailed says at the top of a form why it was not saved. Save is at the
// foot: without the scroll, a long form would seem to have done nothing.
export function FormFailed({ message }: { message: string }) {
    return <p role="alert" ref={showItself} className="rounded-t-[inherit] border-b border-line bg-danger-soft px-5 py-3 text-sm text-danger">{message}</p>;
}

export function FieldRow({ field, error, editing, children }: {
    field: FieldSpec;
    error?: string;
    editing: boolean;
    children: (props: { id: string; describedBy?: string }) => React.ReactNode;
}) {
    const id = `field-${field.name}`;
    const help = field.type === 'password' && editing ? t.passwordKeep : field.help ?? (field.type === 'slug' && field.from && !editing ? t.slugAuto : undefined);
    const describedBy = [error && `${id}-error`, help && `${id}-help`].filter(Boolean).join(' ') || undefined;

    return (
        <div className="flex flex-col gap-1.5">
            <label htmlFor={id} className="flex items-baseline gap-2 text-sm font-medium">
                {field.label}
                {/* Most fields are required, so the exception is what gets a mark.
                    A read-only field asks nothing, so it gets none. */}
                {!field.rules.required && !field.read_only && field.type !== 'toggle' && field.type !== 'slug' && (
                    <span className="text-xs font-normal text-ink-faint">{t.optional}</span>
                )}
            </label>
            {children({ id, describedBy })}
            {error && <p id={`${id}-error`} className="text-sm text-danger">{error}</p>}
            {help && <p id={`${id}-help`} className="text-sm text-ink-muted">{help}</p>}
        </div>
    );
}

// submitting runs a form's submit with the errors of the last attempt gone.
// The library clears those of its inputs itself, but not one set on a
// Repeater as a whole, and a form that has an error left does nothing.
export function submitting(form: Pick<UseFormReturn<Values>, 'clearErrors' | 'handleSubmit'>, run: (values: Values) => unknown) {
    return (e: React.FormEvent) => {
        form.clearErrors();
        return form.handleSubmit(run)(e);
    };
}

// FormField is one field of a form, whichever form it stands in: a record's,
// the settings', a page's, an action's or a Repeater item's. A Hidden field
// shows nothing; its value goes along with the others.
export function FormField({ control, field, conditions, className, editing, path, slug, input, children }: {
    control: Control<Values>;
    field: FieldSpec;
    conditions: Condition[];
    className: string;
    editing: boolean;
    path: string;
    slug: string;
    // input is what only this form knows of the field, such as the label of
    // the record it is on.
    input?: Pick<InputProps, 'label' | 'choices' | 'fileURL' | 'urls' | 'optionsFrom'>;
    children?: React.ReactNode;
}) {
    if (field.type === 'hidden') return null;
    return (
        <ShownWhen control={control} field={field} conditions={conditions} className={className}>
            {field.type === 'repeater' ? (
                <RepeaterRow control={control} field={field} editing={editing} path={path} slug={slug} />
            ) : (
                <Controller
                    name={field.name}
                    control={control}
                    render={({ field: held, fieldState }) => (
                        <FieldRow field={field} error={fieldState.error?.message} editing={editing}>
                            {(row) => (
                                <FieldInput
                                    {...row}
                                    {...input}
                                    field={field}
                                    value={held.value}
                                    onChange={held.onChange}
                                    onBlur={held.onBlur}
                                    invalid={!!fieldState.error}
                                    path={path}
                                    slug={slug}
                                />
                            )}
                        </FieldRow>
                    )}
                />
            )}
            {children}
        </ShownWhen>
    );
}

// RepeaterRow is a Repeater under its label, with the message for it as a
// whole.
function RepeaterRow({ control, field, editing, path, slug }: { control: Control<Values>; field: FieldSpec; editing: boolean; path: string; slug: string }) {
    const { errors } = useFormState({ control, name: field.name });
    return (
        <FieldRow field={field} error={repeaterError(errors[field.name])} editing={editing}>
            {(row) => <RepeaterInput {...row} field={field} control={control} editing={editing} path={path} slug={slug} />}
        </FieldRow>
    );
}

// ShownWhen renders a field only while its VisibleWhen condition holds,
// watching the controlling field as the user types; a read-only field is
// rendered disabled. The server applies the same rules.
export function ShownWhen({ control, field, conditions, className, children }: { control: Control<Values>; field: FieldSpec; conditions: Condition[]; className: string; children: React.ReactNode }) {
    const watched = useWatch({ control, name: conditions.map((c) => c.field), disabled: conditions.length === 0 });
    if (!conditions.every((c, i) => holds(c, watched?.[i]))) return null;
    if (field.read_only) {
        return (
            <fieldset disabled className={`${className} opacity-70`}>
                {children}
            </fieldset>
        );
    }
    return <div className={className}>{children}</div>;
}

// defaultsOf is the create form's starting values: each field's Default.
function defaultsOf(form: FieldSpec[]): Record<string, unknown> {
    const out: Record<string, unknown> = {};
    for (const f of form) if (f.default !== undefined && f.default !== null) out[f.name] = f.default;
    return out;
}

// missingRequired lists the shown required fields left empty, for a check
// before the server's (a wizard step, a form that asks for confirmation).
// An edit leaves a password empty to keep it.
export function missingRequired(fields: FieldSpec[], form: FieldSpec[], values: Values, editing: boolean): FieldSpec[] {
    return fields.filter((f) => {
        if (!f.rules.required || f.read_only || (f.type === 'password' && editing)) return false;
        if (!conditionsOf(f, form).every((c) => holds(c, values[c.field]))) return false;
        const v = values[f.name];
        return v === '' || v === null || v === undefined || (Array.isArray(v) && v.length === 0);
    });
}

export function initialValues(form: FieldSpec[], data?: Record<string, unknown>): Values {
    const out: Values = {};
    for (const f of form) {
        if (isMarker(f)) continue;
        const v = data?.[f.name];
        if (f.type === 'toggle') out[f.name] = v === true;
        else if (f.type === 'belongs_to_many') out[f.name] = Array.isArray(v) ? v.map(String) : [];
        else if (f.type === 'key_value') out[f.name] = v !== undefined ? pairsOf(v) : (f.keys ?? []).map((key) => ({ key, value: '' }));
        else if (f.type === 'repeater') out[f.name] = repeaterItems(v).map((item) => initialValues(f.fields ?? [], item));
        else if (f.type === 'password') out[f.name] = '';
        else if (v === null || v === undefined) out[f.name] = '';
        else if (f.type === 'date') out[f.name] = String(v).slice(0, 10);
        else if (f.type === 'datetime') out[f.name] = momentOf(v);
        else out[f.name] = v;
    }
    return out;
}

// titleOf names the record by its first text field, e.g. the company's name.
function titleOf(resource: ResourceSchema, data?: Record<string, unknown>): string {
    const first = resource.form.find((f) => f.type === 'text');
    const value = first && textOf(data?.[first.name]);
    return value || t.editRecord;
}

// ContentLanguage picks which language the form's Translatable fields show, and
// shows nothing for a form without any. Every form has it: without it the other
// languages could not be filled in.
export function ContentLanguage({ form, className = '' }: { form: FieldSpec[]; className?: string }) {
    const { current, locales } = useContentLocale();
    if (locales.length < 2 || !form.some((f) => f.translatable)) return null;
    return (
        <div role="radiogroup" aria-label={t.contentLanguage} className={`flex items-center gap-2 text-sm text-ink-muted ${className}`}>
            <span>{t.contentLanguage}</span>
            <span className="flex rounded-md bg-surface-sunken p-0.5">
                {locales.map((l) => (
                    <button
                        key={l}
                        type="button"
                        role="radio"
                        aria-checked={l === current}
                        onClick={() => setContentLocale(l)}
                        className={`h-7 min-w-9 rounded px-2 text-xs font-semibold tracking-wide uppercase ${l === current ? 'bg-surface text-ink shadow-sm' : 'text-ink-faint hover:text-ink'}`}
                    >
                        {l}
                    </button>
                ))}
            </span>
        </div>
    );
}
