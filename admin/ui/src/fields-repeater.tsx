// RepeaterInput edits a field.Repeater: a list of items, each a small form
// of the Repeater's sub-fields. Items are held by react-hook-form as an
// array, so an error the server reports on "branches.1.phone" shows under
// that input of that item.

import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-react';
import { Controller, useFieldArray, useWatch, type Control } from 'react-hook-form';

import type { FieldSpec } from './api';
import { FieldInput } from './fields';
import { t } from './i18n';
import { conditionsOf } from './conditions';
import { cellClass, FieldRow, initialValues, isMarker, ShownWhen, type Values } from './RecordForm';

interface Props {
    field: FieldSpec;
    control: Control<Values>;
    editing: boolean;
    path: string;
    slug: string;
}

export function RepeaterInput({ field, control, editing, path, slug }: Props) {
    const { fields: items, append, remove, move } = useFieldArray({ control, name: field.name as never });
    const subs = (field.fields ?? []).filter((f) => !isMarker(f) && f.type !== 'hidden');
    const full = field.max_items !== undefined && field.max_items > 0 && items.length >= field.max_items;

    // A new item starts from its sub-fields' defaults, as a create form does.
    const blank = () => {
        const defaults: Record<string, unknown> = {};
        for (const f of subs) if (f.default !== undefined && f.default !== null) defaults[f.name] = f.default;
        return initialValues(subs, defaults);
    };

    return (
        <div className="flex flex-col gap-3">
            {items.map((item, i) => (
                <div key={item.id} className="rounded-lg border border-line bg-surface-sunken/40">
                    <div className="flex items-center gap-2 border-b border-line px-3 py-2">
                        <span className="grid size-5 place-items-center rounded bg-ink/[0.06] text-[11px] font-semibold text-ink-muted tabular-nums">{i + 1}</span>
                        <ItemTitle control={control} name={`${field.name}.${i}.${field.item_label ?? ''}`} enabled={!!field.item_label} fallback={field.label} />
                        <div className="ms-auto flex items-center">
                            <IconButton label={t.moveUp} disabled={i === 0} onClick={() => move(i, i - 1)}><ArrowUp className="size-3.5" /></IconButton>
                            <IconButton label={t.moveDown} disabled={i === items.length - 1} onClick={() => move(i, i + 1)}><ArrowDown className="size-3.5" /></IconButton>
                            <IconButton label={t.removeEntry} danger onClick={() => remove(i)}><Trash2 className="size-3.5" /></IconButton>
                        </div>
                    </div>
                    <div className="grid grid-cols-1 gap-x-4 gap-y-4 p-3 sm:grid-cols-2">
                        {subs.map((sub) => {
                            // The sub-field under this item's path; a VisibleWhen looks at its siblings.
                            const name = `${field.name}.${i}.${sub.name}`;
                            const spec: FieldSpec = { ...sub, name };
                            const conditions = conditionsOf(sub, subs).map((c) => ({ ...c, field: `${field.name}.${i}.${c.field}` }));
                            return (
                                <ShownWhen key={name} control={control} field={spec} conditions={conditions} className={cellClass(sub, {})}>
                                    <Controller
                                        name={name}
                                        control={control}
                                        render={({ field: input, fieldState }) => (
                                            <FieldRow field={spec} error={fieldState.error?.message} editing={editing}>
                                                {(rowProps) => (
                                                    <FieldInput
                                                        {...rowProps}
                                                        field={spec}
                                                        value={input.value}
                                                        onChange={input.onChange}
                                                        onBlur={input.onBlur}
                                                        invalid={!!fieldState.error}
                                                        path={path}
                                                        slug={slug}
                                                    />
                                                )}
                                            </FieldRow>
                                        )}
                                    />
                                </ShownWhen>
                            );
                        })}
                    </div>
                </div>
            ))}
            {items.length === 0 && <p className="rounded-lg border border-dashed border-line-strong px-3 py-4 text-center text-sm text-ink-muted">{t.noItems}</p>}
            <div>
                <button
                    type="button"
                    disabled={full}
                    onClick={() => append(blank() as never)}
                    className="inline-flex h-8 items-center gap-1.5 rounded-md border border-line-strong bg-surface px-2.5 text-sm font-medium shadow-card transition-colors hover:bg-surface-sunken disabled:opacity-50"
                >
                    <Plus className="size-4" />
                    {field.add_label ?? t.addItem}
                </button>
                {full && <span className="ms-3 text-sm text-ink-muted">{t.itemsFull(field.max_items!)}</span>}
            </div>
        </div>
    );
}

// ItemTitle heads an item with its ItemLabel sub-field's value, as typed.
function ItemTitle({ control, name, enabled, fallback }: { control: Control<Values>; name: string; enabled: boolean; fallback: string }) {
    const value = useWatch({ control, name, disabled: !enabled });
    const text = enabled && value ? String(value) : '';
    return <span className={`truncate text-sm ${text ? 'font-medium' : 'text-ink-muted'}`}>{text || fallback}</span>;
}

function IconButton({ label, disabled, danger, onClick, children }: { label: string; disabled?: boolean; danger?: boolean; onClick: () => void; children: React.ReactNode }) {
    return (
        <button
            type="button"
            aria-label={label}
            title={label}
            disabled={disabled}
            onClick={onClick}
            className={`grid size-7 place-items-center rounded-md text-ink-muted transition-colors disabled:opacity-30 ${danger ? 'hover:bg-danger-soft hover:text-danger' : 'hover:bg-surface-sunken hover:text-ink'}`}
        >
            {children}
        </button>
    );
}

// repeaterItems reads a stored Repeater value: JSON text or a list.
export function repeaterItems(value: unknown): Record<string, unknown>[] {
    if (Array.isArray(value)) return value as Record<string, unknown>[];
    if (typeof value === 'string' && value.trim()) {
        try {
            const parsed = JSON.parse(value);
            return Array.isArray(parsed) ? parsed : [];
        } catch {
            return [];
        }
    }
    return [];
}
