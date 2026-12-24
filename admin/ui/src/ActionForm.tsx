// The dialog of an action that asks for input before it runs, such as
// "Move to category". Its fields render like a record form's; the server
// checks them and answers 422 with field errors, shown in place.

import { LoaderCircle } from 'lucide-react';
import { useEffect, useId, useRef } from 'react';
import { Controller, useForm } from 'react-hook-form';

import { ApiError, type ActionSpec, type ResourceSchema } from './api';
import { FieldInput } from './fields';
import { t } from './i18n';
import { conditionsOf } from './conditions';
import { FieldRow, initialValues, isMarker, ShownWhen, type Values } from './RecordForm';

// givable are the kinds of field a link may fill in: those whose value is
// one piece of text. A password is never taken from an address.
const givable = new Set(['text', 'textarea', 'email', 'number', 'select', 'radio', 'toggle', 'date', 'datetime', 'time', 'belongs_to', 'color', 'money']);

export function ActionFormDialog({ path, resource, action, count, given, filled, busy, onCancel, onSubmit }: {
    path: string;
    resource: ResourceSchema;
    action: ActionSpec;
    count: number;
    // given are values from the address (?action.arrival=2027-01-02).
    given?: Record<string, string>;
    // filled are the record's own values, for an action FromRecord.
    filled?: Record<string, unknown>;
    busy: boolean;
    onCancel: () => void;
    // onSubmit runs the action; it rejects with the server's ApiError.
    onSubmit: (values: Values) => Promise<void>;
}) {
    const ref = useRef<HTMLDialogElement>(null);
    const id = useId();
    const form = action.form ?? [];
    const defaults: Record<string, unknown> = {};
    for (const f of form) {
        const v = given?.[f.name];
        if (v !== undefined && givable.has(f.type)) defaults[f.name] = f.type === 'toggle' ? v === 'true' : f.type === 'number' && v !== '' && !Number.isNaN(Number(v)) ? Number(v) : v;
        else if (filled && f.name in filled && filled[f.name] !== null) defaults[f.name] = filled[f.name];
        else if (f.default !== undefined) defaults[f.name] = f.default;
    }
    const { control, handleSubmit, setError } = useForm<Values>({ defaultValues: initialValues(form, defaults) });
    useEffect(() => ref.current?.showModal(), []);

    // The action's question stands above its button: the form is where the
    // user stops anyway, so it is asked there and not in a second dialog.
    const question = !action.confirm ? undefined
        : action.confirm !== 'default' ? action.confirm
        : action.header ? t.confirmHeaderAction(action.label)
        : t.confirmAction(action.label, count);

    const submit = handleSubmit(async (values) => {
        try {
            await onSubmit(values);
        } catch (err) {
            if (err instanceof ApiError && err.status === 422) {
                for (const [name, errs] of Object.entries(err.errors)) {
                    setError(name, { type: errs[0].rule, message: t.rule(errs[0].rule, errs[0].value) });
                }
                // In a long form the first one may be out of sight.
                const first = form.find((f) => err.errors[f.name]);
                if (first) ref.current?.querySelector<HTMLElement>(`#${CSS.escape(`field-${first.name}`)}`)?.focus();
            }
        }
    });

    return (
        <dialog
            ref={ref}
            aria-labelledby={`${id}-title`}
            aria-describedby={count > 0 ? `${id}-for` : undefined}
            onCancel={(e) => {
                e.preventDefault();
                if (!busy) onCancel();
            }}
            // The dialog is the whole screen and scrolls when the form is
            // taller; the card in it clips nothing, so a picker's list may
            // hang over its edge.
            className="fixed inset-0 m-0 h-dvh max-h-none w-full max-w-none overflow-y-auto border-0 bg-transparent p-0 text-ink open:flex"
        >
            <form noValidate onSubmit={submit} className="m-auto w-[min(30rem,calc(100%-2rem))] rounded-lg border border-line bg-surface shadow-pop animate-pop">
                <header className="border-b border-line px-5 py-4">
                    <h2 id={`${id}-title`} className="text-base font-semibold">{action.label}</h2>
                    {count > 0 && <p id={`${id}-for`} className="mt-0.5 text-sm text-ink-muted">{t.actionFor(count)}</p>}
                </header>
                <div className="flex flex-col gap-5 p-5">
                    {form.filter((f) => !isMarker(f)).map((field) => (
                        <ShownWhen key={field.name} control={control} field={field} conditions={conditionsOf(field, form)} className="min-w-0">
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
                                                slug={resource.slug}
                                            />
                                        )}
                                    </FieldRow>
                                )}
                            />
                        </ShownWhen>
                    ))}
                </div>
                <footer className="sticky bottom-0 z-10 flex flex-wrap items-center justify-end gap-x-2 gap-y-3 rounded-b-lg border-t border-line bg-surface px-5 py-3">
                    {question && (
                        <div id={`${id}-question`} className="basis-full text-sm">
                            <p className="font-medium">{question}</p>
                            {action.destructive && <p className="mt-0.5 text-ink-muted">{t.confirmDeleteBody}</p>}
                        </div>
                    )}
                    <button type="button" onClick={onCancel} disabled={busy} className="h-9 rounded-md px-3 text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink">{t.cancel}</button>
                    <button
                        type="submit"
                        aria-describedby={question ? `${id}-question` : undefined}
                        disabled={busy}
                        className={`inline-flex h-9 items-center gap-2 rounded-md px-3.5 text-sm font-medium disabled:opacity-60 ${action.destructive ? 'bg-danger text-on-danger' : 'bg-ink text-canvas'}`}
                    >
                        {busy && <LoaderCircle className="size-4 animate-spin" />}
                        {action.label}
                    </button>
                </footer>
            </form>
        </dialog>
    );
}
