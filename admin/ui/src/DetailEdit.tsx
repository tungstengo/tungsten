// InlineEdit lets a value on the detail page be changed where it stands: a
// pencil beside it opens the form's own input for that one field, and Save
// sends just that field through the same update as the form (rules,
// permissions, activity log, the version check).

import { useQuery, useQueryClient } from '@tanstack/react-query';
import { LoaderCircle, Pencil } from 'lucide-react';
import { useState } from 'react';

import { ApiError, fetchRecord, updateRecord, type FieldSpec, type ResourceSchema } from './api';
import { FieldInput } from './fields';
import { t } from './i18n';
import { initialValues } from './RecordForm';

// Fields whose input needs the whole form (a Repeater's items) or a flow of
// its own (uploads, passwords) are edited on the form page instead.
const notInline = new Set(['repeater', 'file', 'password', 'hidden', 'section', 'tab', 'step']);

export function inlineField(resource: ResourceSchema, name: string): FieldSpec | undefined {
    if (!resource.can.update) return undefined;
    const f = resource.form.find((x) => x.name === name);
    if (!f || notInline.has(f.type) || f.read_only || f.only === 'create') return undefined;
    return f;
}

export function InlineEdit({ path, resource, id, field, children }: {
    path: string;
    resource: ResourceSchema;
    id: string;
    field: FieldSpec;
    children: React.ReactNode;
}) {
    const queries = useQueryClient();
    const [editing, setEditing] = useState(false);
    const [value, setValue] = useState<unknown>();
    const [error, setError] = useState<string>();
    const [saving, setSaving] = useState(false);
    const record = useQuery({
        queryKey: ['record', resource.slug, id],
        queryFn: () => fetchRecord(path, resource.slug, id),
        enabled: editing,
    });
    const current = record.data ? initialValues([field], record.data.data)[field.name] : undefined;
    const shown = value === undefined ? current : value;

    const close = () => {
        setEditing(false);
        setValue(undefined);
        setError(undefined);
    };

    const save = async () => {
        setSaving(true);
        setError(undefined);
        try {
            await updateRecord(path, resource.slug, id, { [field.name]: shown, _version: record.data?.version });
            for (const key of ['view', 'list', 'record', 'activity', 'dashboard']) await queries.invalidateQueries({ queryKey: [key] });
            close();
        } catch (e) {
            if (e instanceof ApiError && e.status === 422) {
                const first = Object.values(e.errors)[0]?.[0];
                setError(first ? t.rule(first.rule, first.value) : e.message);
            } else if (e instanceof ApiError && e.status === 409) {
                setError(t.inlineConflict);
                await queries.invalidateQueries({ queryKey: ['record', resource.slug, id] });
                setValue(undefined);
            } else {
                setError(e instanceof Error ? e.message : String(e));
            }
        } finally {
            setSaving(false);
        }
    };

    if (!editing) {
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

    const inputId = `inline-${field.name}`;
    return (
        <form
            onSubmit={(e) => { e.preventDefault(); void save(); }}
            onKeyDown={(e) => {
                // Escape closes an open picker first; only then the editor...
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
                    onChange={setValue}
                    onBlur={() => {}}
                    invalid={!!error}
                    describedBy={error ? `${inputId}-error` : undefined}
                    path={path}
                    slug={resource.slug}
                    label={record.data?.labels[field.name]}
                    choices={record.data?.choices?.[field.name]}
                    urls={record.data?.urls}
                />
            )}
            {error && <p id={`${inputId}-error`} className="text-sm text-danger">{error}</p>}
            <div className="flex gap-2">
                <button
                    type="submit"
                    disabled={saving || record.isPending}
                    className="inline-flex h-8 items-center gap-1.5 rounded-md bg-ink px-3 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60"
                >
                    {saving && <LoaderCircle className="size-3.5 animate-spin" />}
                    {t.save}
                </button>
                <button type="button" onClick={close} className="h-8 rounded-md px-3 text-sm text-ink-muted hover:bg-surface-sunken hover:text-ink">
                    {t.cancel}
                </button>
            </div>
        </form>
    );
}
