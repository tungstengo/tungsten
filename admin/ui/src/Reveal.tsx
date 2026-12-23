// A value the user sees once: a key an action just made, a first password.
// The panel keeps it nowhere, so it is shown in a dialog of the app, not of
// the page or menu that asked for it, which may be gone when it arrives.

import { Check, Copy } from 'lucide-react';
import { useEffect, useId, useRef, useState, useSyncExternalStore } from 'react';

import { t } from './i18n';

interface Shown {
    value: string;
    // message is the action's own, above the value.
    message?: string;
    // note is the action's as well, below it.
    note?: string;
    // after runs when the user closes the dialog.
    after?: () => void;
}

let shown: Shown | undefined;
const listeners = new Set<() => void>();
const show = (next: Shown | undefined) => {
    shown = next;
    for (const l of listeners) l();
};
const subscribe = (l: () => void) => {
    listeners.add(l);
    return () => listeners.delete(l);
};

// reveal shows what an action's answer reveals once, until the user closes
// it.
export const reveal = (value: string, { message, note }: { message?: string; note?: string }, after?: () => void) => show({ value, message, note, after });

// RevealDialog closes by its button alone: the value is gone for good, and
// an Escape pressed too soon would lose it.
export function RevealDialog() {
    const now = useSyncExternalStore(subscribe, () => shown);
    return now ? <Dialog key={now.value} {...now} /> : null;
}

function Dialog({ value, message, note, after }: Shown) {
    const ref = useRef<HTMLDialogElement>(null);
    const text = useRef<HTMLTextAreaElement>(null);
    const button = useRef<HTMLButtonElement>(null);
    const [copied, setCopied] = useState(false);
    const id = useId();
    useEffect(() => {
        ref.current?.showModal();
        button.current?.focus();
    }, []);

    const copy = async () => {
        // Selected as well, for a page without https, where the browser
        // gives no clipboard: Ctrl+C then does it.
        text.current?.select();
        try {
            await navigator.clipboard.writeText(value);
            setCopied(true);
        } catch {
            setCopied(false);
        }
    };
    const close = () => {
        ref.current?.close();
        show(undefined);
        after?.();
    };

    return (
        <dialog
            ref={ref}
            aria-labelledby={`${id}-title`}
            aria-describedby={`${id}-body`}
            onCancel={(e) => e.preventDefault()}
            onKeyDown={(e) => e.key === 'Escape' && e.preventDefault()}
            className="m-auto w-[min(32rem,calc(100%-2rem))] rounded-lg border border-line bg-surface p-0 text-ink shadow-pop animate-pop"
        >
            <div className="p-5">
                <h2 id={`${id}-title`} className="text-base font-semibold">{message || t.revealTitle}</h2>
                <p id={`${id}-body`} className="mt-1 text-sm text-ink-muted">{t.revealBody}</p>
                <textarea
                    ref={text}
                    readOnly
                    aria-labelledby={`${id}-title`}
                    value={value}
                    rows={Math.min(6, Math.max(2, Math.ceil(value.length / 48)))}
                    onFocus={(e) => e.target.select()}
                    dir="ltr"
                    className="mt-4 w-full resize-none rounded-md border border-line bg-surface-sunken px-3 py-2 font-mono text-sm break-all"
                />
                {note && <p className="mt-3 text-sm break-words text-ink-muted">{note}</p>}
            </div>
            <div className="flex justify-end gap-2 border-t border-line px-5 py-3">
                <button type="button" onClick={close} className="h-9 rounded-md px-3 text-sm font-medium text-ink-muted hover:bg-surface-sunken hover:text-ink">
                    {t.close}
                </button>
                <button ref={button} type="button" onClick={copy} className="inline-flex h-9 items-center gap-2 rounded-md bg-ink px-4 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90">
                    {copied ? <Check className="size-4" /> : <Copy className="size-4" />}
                    <span aria-live="polite">{copied ? t.copied : t.copy}</span>
                </button>
            </div>
        </dialog>
    );
}
