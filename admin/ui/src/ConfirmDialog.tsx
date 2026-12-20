import { LoaderCircle } from 'lucide-react';
import { useEffect, useId, useRef } from 'react';

import { t } from './i18n';

interface Props {
    open: boolean;
    title: string;
    body?: string;
    confirmLabel: string;
    busyLabel?: string;
    destructive?: boolean;
    busy: boolean;
    // error is why the last try failed, shown in the dialog itself: a
    // message behind it would go unseen.
    error?: string;
    onCancel: () => void;
    onConfirm: () => void;
}

// ConfirmDialog asks before an action runs; it uses the native <dialog> so
// focus, Escape and the backdrop behave as the browser does. A screen reader
// reads its title and question; a destructive one opens on Cancel, so a key
// pressed too soon does not delete.
export function ConfirmDialog({ open, title, body, confirmLabel, busyLabel, destructive, busy, error, onCancel, onConfirm }: Props) {
    const ref = useRef<HTMLDialogElement>(null);
    const id = useId();
    useEffect(() => {
        if (open) ref.current?.showModal();
        else ref.current?.close();
    }, [open]);

    return (
        <dialog
            ref={ref}
            aria-labelledby={`${id}-title`}
            aria-describedby={body ? `${id}-body` : undefined}
            onCancel={(e) => {
                e.preventDefault();
                if (!busy) onCancel();
            }}
            className="m-auto w-[min(26rem,calc(100%-2rem))] rounded-lg border border-line bg-surface p-0 text-ink shadow-pop animate-pop"
        >
            <div className="p-5">
                <h2 id={`${id}-title`} className="text-base font-semibold">
                    {title}
                </h2>
                {body && (
                    <p id={`${id}-body`} className="mt-1 text-sm text-ink-muted">
                        {body}
                    </p>
                )}
                {error && (
                    <p role="alert" className="mt-3 rounded-md bg-danger-soft px-3 py-2 text-sm text-danger">
                        {error}
                    </p>
                )}
            </div>
            <div className="flex justify-end gap-2 border-t border-line px-5 py-3">
                <button type="button" autoFocus={destructive} disabled={busy} onClick={onCancel} className="h-9 rounded-md px-3 text-sm font-medium text-ink-muted hover:bg-surface-sunken hover:text-ink">
                    {t.cancel}
                </button>
                <button
                    type="button"
                    autoFocus={!destructive}
                    disabled={busy}
                    onClick={onConfirm}
                    className={`inline-flex h-9 items-center gap-2 rounded-md px-4 text-sm font-medium shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60 ${
                        destructive ? 'bg-danger text-on-danger' : 'bg-ink text-canvas'
                    }`}
                >
                    {busy && <LoaderCircle className="size-4 animate-spin" />}
                    {busy ? (busyLabel ?? confirmLabel) : confirmLabel}
                </button>
            </div>
        </dialog>
    );
}
