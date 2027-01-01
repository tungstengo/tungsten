// Actions on list rows: the bar that appears when rows are selected, the
// "⋯" menu at the end of each row, and the confirmation they share.

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Dot, Ellipsis, Pencil, Trash2, X } from 'lucide-react';
import { iconFor } from './icons';
import { useEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';

import { ActionFormDialog } from './ActionForm';
import { ApiError, fetchActionValues, runAction, type ActionSpec, type ResourceSchema, type Row } from './api';
import { ConfirmDialog } from './ConfirmDialog';
import { t } from './i18n';
import { useMenuKeys } from './menu';
import { afterWrite } from './refresh';
import { reveal } from './Reveal';

const builtinLabels: Record<string, () => string> = { delete: () => t.deleteSelected, restore: () => t.restore, force_delete: () => t.forceDelete };
const labelOf = (a: ActionSpec) => a.label || builtinLabels[a.name]?.() || a.name;

// useActionRunner runs an action, asking first when the action wants it, and
// reports the result. It returns the function to start one and the dialog.
export function useActionRunner(
    path: string,
    resource: ResourceSchema,
    notify: (m: string, failed?: boolean) => void,
    onDone: () => void,
    onRan?: (action: ActionSpec) => void,
) {
    const queries = useQueryClient();
    const [pending, setPending] = useState<{ action: ActionSpec; ids: Row['id'][] }>();

    const [asking, setAsking] = useState<{ action: ActionSpec; ids: Row['id'][]; given?: Record<string, string>; filled?: Record<string, unknown> }>();

    const run = useMutation({
        mutationFn: (p: { action: ActionSpec; ids: Row['id'][]; values?: Record<string, unknown> }) => runAction(path, resource.slug, p.action.name, p.ids, p.values),
        onSuccess: async (res, p) => {
            // At once: a redirect would have the browser ask about a form that
            // has run.
            flushSync(() => {
                setPending(undefined);
                setAsking(undefined);
            });
            // First of all: what it shows is not to be had again.
            if (res.reveal) reveal(res.reveal, res, res.redirect ? () => window.location.assign(res.redirect!) : undefined);
            await afterWrite(queries, { gone: p.action.name === 'delete' || p.action.name === 'force_delete' });
            // An action may send the browser elsewhere, such as an app page.
            if (res.redirect && !res.reveal) {
                window.location.assign(res.redirect);
                return;
            }
            if (!res.reveal) notify(res.message || doneMessage(p.action.name, res.count, !!resource.soft_deletes));
            onDone();
            onRan?.(p.action);
        },
        onError: (err, p) => {
            setPending(undefined);
            // A form's field errors stay in its dialog.
            if (p.values && err instanceof ApiError && err.onFields) return;
            setAsking(undefined);
            notify(err.message, true);
        },
    });

    // given are values a link put in the form; they are only shown in it.
    // An action FromRecord, run on one record, opens with its values.
    const start = (action: ActionSpec, ids: Row['id'][], given?: Record<string, string>) => {
        if (ids.length === 0 && !action.header) return;
        if (action.form?.length && action.from_record && ids.length === 1) {
            fetchActionValues(path, resource.slug, action.name, ids[0]).then(
                (res) => setAsking({ action, ids, given, filled: res.values }),
                (err: Error) => notify(err.message, true),
            );
        } else if (action.form?.length) setAsking({ action, ids, given });
        else if (action.confirm) setPending({ action, ids });
        else run.mutate({ action, ids });
    };

    const p = pending;
    const dialog = (
        <>
        {asking && (
            <ActionFormDialog
                path={path}
                resource={resource}
                action={asking.action}
                count={asking.ids.length}
                given={asking.given}
                filled={asking.filled}
                busy={run.isPending}
                onCancel={() => setAsking(undefined)}
                onSubmit={async (values) => {
                    await run.mutateAsync({ action: asking.action, ids: asking.ids, values });
                }}
            />
        )}
        <ConfirmDialog
            open={!!p}
            title={
                !p ? '' : p.action.confirm && p.action.confirm !== 'default' ? p.action.confirm
                : p.action.name === 'delete' ? (resource.soft_deletes ? t.confirmTrashMany(p.ids.length) : t.confirmDeleteMany(p.ids.length))
                : p.action.name === 'force_delete' ? t.confirmForceMany(p.ids.length)
                : p.action.header ? t.confirmHeaderAction(labelOf(p.action))
                : t.confirmAction(labelOf(p.action), p.ids.length)
            }
            body={p?.action.name === 'delete' && resource.soft_deletes ? t.confirmTrashBody : p?.action.destructive ? t.confirmDeleteBody : undefined}
            confirmLabel={p ? labelOf(p.action) : ''}
            destructive={p?.action.destructive}
            busy={run.isPending}
            onCancel={() => setPending(undefined)}
            onConfirm={() => p && run.mutate(p)}
        />
        </>
    );

    return { start, dialog, busy: run.isPending };
}

function doneMessage(action: string, n: number, softDeletes: boolean): string {
    if (action === 'delete') return softDeletes ? t.trashedMany(n) : t.deletedMany(n);
    if (action === 'restore') return t.restoredMany(n);
    if (action === 'force_delete') return t.deletedMany(n);
    return t.actionDone;
}

export function SelectionBar({ actions, count, onRun, onClear }: { actions: ActionSpec[]; count: number; onRun: (a: ActionSpec) => void; onClear: () => void }) {
    if (count === 0) return null;
    const bulk = actions.filter((a) => a.bulk);

    return (
        <div role="toolbar" aria-label={t.selected(count)} className="pointer-events-none fixed inset-x-0 bottom-6 z-20 flex justify-center px-4">
            <div className="pointer-events-auto flex items-center gap-1 rounded-xl border border-line bg-ink py-1.5 pe-1.5 ps-4 text-sm text-canvas shadow-pop animate-pop">
                <span className="me-2 font-medium tabular-nums">{t.selected(count)}</span>
                {bulk.filter((a) => !a.destructive).map((a) => (
                    <button key={a.name} type="button" onClick={() => onRun(a)} className="h-8 rounded-lg px-3 font-medium hover:bg-canvas/10">
                        {labelOf(a)}
                    </button>
                ))}
                {bulk.filter((a) => a.destructive).map((a) => {
                    const Icon = a.icon ? iconFor(a.icon) : Trash2;
                    return (
                        <button key={a.name} type="button" onClick={() => onRun(a)} className="inline-flex h-8 items-center gap-1.5 rounded-lg px-3 font-medium text-danger-on-ink hover:bg-canvas/10">
                            <Icon className="size-4" />
                            {labelOf(a)}
                        </button>
                    );
                })}
                <span className="mx-1 h-5 w-px bg-canvas/20" />
                <button type="button" onClick={onClear} aria-label={t.clearSelection} title={t.clearSelection} className="grid size-8 place-items-center rounded-lg hover:bg-canvas/10">
                    <X className="size-4" />
                </button>
            </div>
        </div>
    );
}

// available leaves out the actions a record does not meet the When rules
// of; the server names them in the record's _unavailable.
export function available(actions: ActionSpec[], record: Record<string, unknown> | undefined): ActionSpec[] {
    const off = record?._unavailable;
    return Array.isArray(off) && off.length > 0 ? actions.filter((a) => !off.includes(a.name)) : actions;
}

// name is the record's, where a page has many of these menus.
export function RowMenu({ name, actions, disabled, editHref, onEdit, onRun }: { name?: string; actions: ActionSpec[]; disabled?: boolean; editHref?: string; onEdit?: (e: React.MouseEvent) => void; onRun: (a: ActionSpec) => void }) {
    const [open, setOpen] = useState(false);
    const [pos, setPos] = useState<{ top: number; left?: number; right?: number; up: boolean }>();
    const root = useRef<HTMLDivElement>(null);
    const button = useRef<HTMLButtonElement>(null);
    const menu = useRef<HTMLDivElement>(null);
    const menuKeys = useMenuKeys(open && !!pos, () => setOpen(false), menu, button);
    const rowActions = actions.filter((a) => a.row || a.name === 'delete');

    // The table scrolls, so the menu is placed against the viewport to never
    // be clipped; near the bottom it opens upwards.
    const toggleOpen = (button: HTMLElement) => {
        if (open) return setOpen(false);
        const r = button.getBoundingClientRect();
        const up = window.innerHeight - r.bottom < 220;
        // It lines up with the button's end edge: the right one, or the
        // left one right to left.
        const rtl = document.documentElement.dir === 'rtl';
        setPos(rtl ? { top: up ? r.top - 4 : r.bottom + 4, left: r.left, up } : { top: up ? r.top - 4 : r.bottom + 4, right: window.innerWidth - r.right, up });
        setOpen(true);
    };
    useEffect(() => {
        if (!open) return;
        const close = () => setOpen(false);
        // Only a scroll that moves the button closes the menu: the event of
        // one just before the click arrives after the menu has opened.
        const at = root.current?.getBoundingClientRect();
        const moved = () => {
            const now = root.current?.getBoundingClientRect();
            if (!at || !now || Math.abs(now.top - at.top) > 2 || Math.abs(now.left - at.left) > 2) close();
        };
        window.addEventListener('scroll', moved, true);
        window.addEventListener('resize', close);
        return () => {
            window.removeEventListener('scroll', moved, true);
            window.removeEventListener('resize', close);
        };
    }, [open]);

    useEffect(() => {
        if (!open) return;
        const close = (e: MouseEvent) => !root.current?.contains(e.target as Node) && setOpen(false);
        const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
        document.addEventListener('mousedown', close);
        document.addEventListener('keydown', esc);
        return () => {
            document.removeEventListener('mousedown', close);
            document.removeEventListener('keydown', esc);
        };
    }, [open]);

    if (rowActions.length === 0 && !editHref) return null;

    const item = 'flex w-full items-center gap-2 px-3 py-1.5 text-start text-sm hover:bg-surface-sunken';
    return (
        <div ref={root} className="relative" onClick={(e) => e.stopPropagation()}>
            <button
                ref={button}
                type="button"
                aria-label={name ? `${t.rowActions}: ${name}` : t.rowActions}
                aria-haspopup="menu"
                aria-expanded={open}
                disabled={disabled}
                onClick={(e) => toggleOpen(e.currentTarget)}
                className="grid size-8 place-items-center rounded-md text-ink-faint hover:bg-surface-sunken hover:text-ink"
            >
                <Ellipsis className="size-4" />
            </button>
            {open && pos && (
                <div
                    ref={menu}
                    role="menu"
                    aria-label={t.rowActions}
                    onKeyDown={menuKeys}
                    style={{ top: pos.top, left: pos.left, right: pos.right, transform: pos.up ? 'translateY(-100%)' : undefined }}
                    className="fixed z-30 min-w-44 overflow-hidden rounded-lg border border-line bg-surface py-1 text-start shadow-pop animate-pop"
                >
                    {editHref && (
                        <a role="menuitem" href={editHref} onClick={onEdit} className={item}>
                            <Pencil className="size-4 text-ink-faint" />
                            {t.edit}
                        </a>
                    )}
                    {rowActions.filter((a) => !a.destructive).map((a) => {
                        // An action names its icon; one that names none gets a plain
                        // mark, so the labels line up under Edit's.
                        const Icon = a.icon ? iconFor(a.icon) : Dot;
                        return (
                            <button key={a.name} role="menuitem" type="button" onClick={() => { setOpen(false); onRun(a); }} className={item}>
                                <Icon className="size-4 text-ink-faint" />
                                {labelOf(a)}
                            </button>
                        );
                    })}
                    {(editHref || rowActions.some((a) => !a.destructive)) && rowActions.some((a) => a.destructive) && <div role="separator" className="my-1 h-px bg-line" />}
                    {rowActions.filter((a) => a.destructive).map((a) => {
                        const Icon = a.icon ? iconFor(a.icon) : Trash2;
                        return (
                            <button key={a.name} role="menuitem" type="button" onClick={() => { setOpen(false); onRun(a); }} className={`${item} text-danger`}>
                                <Icon className="size-4" />
                                {labelOf(a)}
                            </button>
                        );
                    })}
                </div>
            )}
        </div>
    );
}
