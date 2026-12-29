// InlineEdit lets a value on the detail page be changed where it stands: a
// pencil beside it opens the form's own input for that one field, and Save
// sends just that field through the same update as the form (rules,
// permissions, activity log, the version check).

import { useQuery, useQueryClient } from '@tanstack/react-query';
import { LoaderCircle, Pencil } from 'lucide-react';
import { useId, useState } from 'react';

import { ApiError, fetchRecord, updateRecord, type FieldSpec, type ResourceSchema } from './api';
import { FieldInput } from './fields';
import { useHeld } from './held';
import { t } from './i18n';
import { initialValues } from './RecordForm';
import { afterWrite } from './refresh';
import { UploadForm, useUploading } from './uploads';

// Fields whose input needs the whole form (a Repeater's items) or a flow of
// its own (uploads, passwords) are edited on the form page instead.
const notInline = new Set(['repeater', 'file', 'password', 'hidden', 'section', 'tab', 'step']);

export function inlineField(resource: ResourceSchema, name: string): FieldSpec | undefined {
    if (!resource.can.update) return undefined;
    const f = resource.form.find((x) => x.name === name);
    if (!f || notInline.has(f.type) || f.read_only || f.only === 'create') return undefined;
    return f;
}

type Props = {
    path: string;
    resource: ResourceSchema;
    id: string;
    field: FieldSpec;
};

export function InlineEdit({ children, ...props }: Props & { children: React.ReactNode }) {
    const [editing, setEditing] = useState(false);
    // Of a save that fails after the pencil was closed too: it is told when
    // the pencil is opened again.
    const [error, setError] = useState<string>();
    const { field } = props;

    if (editing) {
        const close = () => {
            setEditing(false);
            setError(undefined);
        };
        return <Opened {...props} close={close} error={error} setError={setError} />;
    }
    return (
        <div className="group/edit flex min-w-0 items-start gap-1">
            <div className="min-w-0 flex-1">{children}</div>
            <button
                type="button"
                onClick={() => setEditing(true)}
                aria-label={t.editField(field.label)}
                title={t.editField(field.label)}
                className="-my-1 grid size-7 shrink-0 place-items-center rounded-md text-ink-faint opacity-0 transition-opacity group-hover/edit:opacity-100 hover:bg-surface-sunken hover:text-ink focus-visible:opacity-100 max-md:opacity-100"
            >
                <Pencil className="size-3.5" />
            </button>
        </div>
    );
}

type Open = Props & {
    close: () => void;
    error?: string;
    setError: (error?: string) => void;
};

// Opened is a form of its own each time the pencil is opened: it does not
// wait for an upload that was given up with the one before.
function Opened(props: Open) {
    return (
        <UploadForm.Provider value={useId()}>
            <Editor {...props} />
        </UploadForm.Provider>
    );
}

// Editor is the open pencil. What was typed in it, and an upload still on its
// way, goes with it when it closes.
function Editor({ path, resource, id, field, close, error, setError }: Open) {
    const queries = useQueryClient();
    const [value, setValue] = useState<unknown>();
    const [saving, setSaving] = useState(false);
    const record = useQuery({
        queryKey: ['record', resource.slug, id],
        queryFn: () => fetchRecord(path, resource.slug, id),
    });
    const { data: held, setTyped } = useHeld(record.data);
    const current = held ? initialValues([field], held.data)[field.name] : undefined;
    const shown = value === undefined ? current : value;
    // Only this value is sent, so a newer record in which it is the same is
    // taken as read; one in which it changed is told on saving.
    const newest = record.data && JSON.stringify(initialValues([field], record.data.data)[field.name]) === JSON.stringify(current) ? record.data : held;

    // As the record's form does, the pencil waits for a file on its way.
    const uploading = useUploading();

    const save = async () => {
        setSaving(true);
        setError(undefined);
        try {
            await updateRecord(path, resource.slug, id, { [field.name]: shown, _version: newest?.version });
            await afterWrite(queries);
            close();
        } catch (e) {
            if (e instanceof ApiError && e.status === 422) {
                const first = Object.values(e.errors)[0]?.[0];
                setError(first ? t.rule(first.rule, first.value) : e.message);
            } else if (e instanceof ApiError && e.status === 409) {
                setError(t.inlineConflict);
                await queries.invalidateQueries({ queryKey: ['record', resource.slug, id] });
                setValue(undefined);
                setTyped(false);
            } else {
                setError(e instanceof Error ? e.message : String(e));
            }
        } finally {
            setSaving(false);
        }
    };

    const inputId = `inline-${field.name}`;
    return (
        <form
            onSubmit={(e) => { e.preventDefault(); void save(); }}
            onKeyDown={(e) => {
                // Escape closes an open picker first; only then the editor.
                if (e.key !== 'Escape' || (e.target as HTMLElement).getAttribute('aria-expanded') === 'true' || e.defaultPrevented) return;
                e.stopPropagation();
                close();
            }}
            className="flex flex-col gap-2"
        >
            {record.isPending ? (
                <LoaderCircle className="size-4 animate-spin text-ink-faint" />
            ) : (
                <FieldInput
                    field={field}
                    id={inputId}
                    value={shown}
                    onChange={(v) => {
                        setValue(v);
                        setTyped(true);
                    }}
                    onBlur={() => {}}
                    invalid={!!error}
                    describedBy={error ? `${inputId}-error` : undefined}
                    path={path}
                    slug={resource.slug}
                    label={held?.labels[field.name]}
                    choices={held?.choices?.[field.name]}
                    urls={held?.urls}
                />
            )}
            {error && <p id={`${inputId}-error`} className="text-sm text-danger">{error}</p>}
            <div className="flex gap-2">
                <button
                    type="submit"
                    disabled={saving || record.isPending || uploading}
                    className="inline-flex h-8 items-center gap-1.5 rounded-md bg-ink px-3 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60"
                >
                    {(saving || uploading) && <LoaderCircle className="size-3.5 animate-spin" />}
                    {uploading ? t.uploading : t.save}
                </button>
                <button type="button" onClick={close} className="h-8 rounded-md px-3 text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink">
                    {t.cancel}
                </button>
            </div>
        </form>
    );
}
