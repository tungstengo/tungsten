// Hint is a column's Help beside its header: a small mark that opens the
// words. A popover, so the table's own scrolling does not cut it, and a
// button, so the keyboard and a finger reach it, not only a mouse.

import { useId, useRef } from 'react';
import { CircleQuestionMark } from 'lucide-react';

export function Hint({ label, text }: { label: string; text: string }) {
    const id = useId();
    const words = useRef<HTMLSpanElement>(null);
    return (
        <>
            <button
                type="button"
                popoverTarget={id}
                aria-label={label ? `${label}: ${text}` : text}
                title={text}
                onClick={(e) => {
                    // Under the mark, inside the window.
                    const at = e.currentTarget.getBoundingClientRect();
                    const box = words.current;
                    if (!box) return;
                    box.style.top = `${at.bottom + 6}px`;
                    box.style.left = `${Math.max(8, Math.min(at.left - 8, window.innerWidth - 272))}px`;
                }}
                className="ms-1 inline-grid size-5 place-items-center rounded align-middle text-ink-faint hover:text-ink"
            >
                <CircleQuestionMark className="size-3.5" aria-hidden />
            </button>
            <span
                ref={words}
                id={id}
                popover="auto"
                aria-hidden
                className="fixed inset-auto m-0 w-max max-w-64 rounded-lg border border-line bg-surface px-3 py-2 text-start text-xs font-normal whitespace-normal text-ink shadow-pop"
            >
                {text}
            </span>
        </>
    );
}
