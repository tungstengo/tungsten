// The dialog of an action that asks for input before it runs, such as
// "Move to category". Its fields render like a record form's; the server
// checks them and answers 422 with field errors, shown in place.

import { LoaderCircle } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { Controller, useForm } from 'react-hook-form';

import { ApiError, type ActionSpec, type ResourceSchema } from './api';
import { FieldInput } from './fields';
import { t } from './i18n';
import { FieldRow, initialValues, isMarker, ShownWhen, type Values } from './RecordForm';

export function ActionFormDialog({ path, resource, action, count, busy, onCancel, onSubmit }: {
    path: string;
    resource: ResourceSchema;
    action: ActionSpec;
    count: number;
    busy: boolean;
    onCancel: () => void;
    // onSubmit runs the action; it rejects with the server's ApiError.
    onSubmit: (values: Values) => Promise<void>;
}) {
    const ref = useRef<HTMLDialogElement>(null);
    const form = action.form ?? [];
    const defaults: Record<string, unknown> = {};
    for (const f of form) if (f.default !== undefined) defaults[f.name] = f.default;
    const { control, handleSubmit, setError } = useForm<Values>({ defaultValues: initialValues(form, defaults) });
    useEffect(() => ref.current?.showModal(), []);

    const submit = handleSubmit(async (values) => {
        try {
            await onSubmit(values);
        } catch (err) {
            if (err instanceof ApiError && err.status === 422) {
                for (const [name, errs] of Object.entries(err.errors)) {
                    setError(name, { type: errs[0].rule, message: t.rule(errs[0].rule, errs[0].value) });
                }
            }
        }
    });

    return (
        <dialog
            ref={ref}
            onCancel={(e) => {
                e.preventDefault();
                if (!busy) onCancel();
            }}
            className="m-auto w-[min(30rem,calc(100%-2rem))] overflow-visible rounded-lg border border-line bg-surface p-0 text-ink shadow-pop animate-pop"
        >
            <form noValidate onSubmit={submit}>
                <header className="border-b border-line px-5 py-4">
                    <h2 className="text-base font-semibold">{action.label}</h2>
                    {count > 0 && <p className="mt-0.5 text-sm text-ink-muted">{t.actionFor(count)}</p>}
                </header>
                <div className="flex flex-col gap-5 p-5">
                    {form.filter((f) => !isMarker(f)).map((field) => (
                        <ShownWhen key={field.name} control={control} field={field} className="min-w-0">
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
                <footer className="flex justify-end gap-2 border-t border-line px-5 py-3">
                    <button type="button" onClick={onCancel} disabled={busy} className="h-9 rounded-md px-3 text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink">{t.cancel}</button>
                    <button
                        type="submit"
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
