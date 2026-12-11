// Keyboard shortcuts and the "?" window that lists them.

import { X } from 'lucide-react';
import { useEffect } from 'react';

import { t } from './i18n';

const mod = navigator.platform.startsWith('Mac') ? '⌘' : 'Ctrl';

export function ShortcutsDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
    useEffect(() => {
        if (!open) return;
        const esc = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
        window.addEventListener('keydown', esc);
        return () => window.removeEventListener('keydown', esc);
    }, [open, onClose]);
    if (!open) return null;

    const rows: [string[], string][] = [
        [[mod, 'K'], t.shortcutSearch],
        [['/'], t.shortcutSearch],
        [['G', 'D'], t.shortcutDashboard],
        [['N'], t.shortcutNew],
        [['?'], t.shortcutHelp],
        [['Esc'], t.shortcutClose],
    ];
    return (
        <div className="fixed inset-0 z-40 grid place-items-center bg-black/40 p-4" onMouseDown={onClose}>
            <div role="dialog" aria-modal="true" aria-labelledby="shortcuts-title" onMouseDown={(e) => e.stopPropagation()} className="w-full max-w-sm adm-card rounded-xl border border-line bg-surface shadow-pop animate-pop">
                <header className="flex items-center justify-between border-b border-line px-5 py-3.5">
                    <h2 id="shortcuts-title" className="text-[15px] font-semibold">{t.shortcuts}</h2>
                    <button type="button" onClick={onClose} aria-label={t.cancel} className="grid size-7 place-items-center rounded-md text-ink-faint hover:bg-surface-sunken hover:text-ink">
                        <X className="size-4" />
                    </button>
                </header>
                <dl className="divide-y divide-line px-5 py-1">
                    {rows.map(([keys, label], i) => (
                        <div key={i} className="flex items-center justify-between gap-4 py-2.5 text-sm">
                            <dt className="text-ink-muted">{label}</dt>
                            <dd className="flex gap-1">
                                {keys.map((k) => <kbd key={k} className="min-w-6 rounded border border-line-strong bg-surface-sunken px-1.5 py-0.5 text-center text-xs font-medium">{k}</kbd>)}
                            </dd>
                        </div>
                    ))}
                </dl>
            </div>
        </div>
    );
}

// useShortcuts wires the single-key shortcuts; they never fire while the
// user types in a field or holds a modifier.
export function useShortcuts(handlers: { help: () => void; dashboard: () => void; create?: () => void }) {
    useEffect(() => {
        let pendingG = 0;
        const onKey = (e: KeyboardEvent) => {
            const el = e.target as HTMLElement;
            if (e.metaKey || e.ctrlKey || e.altKey || el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName)) return;
            if (document.querySelector('dialog[open], [role="dialog"]')) return;
            const k = e.key.toLowerCase();
            if (e.key === '?') {
                e.preventDefault();
                handlers.help();
            } else if (k === 'g') {
                pendingG = Date.now();
            } else if (k === 'd' && Date.now() - pendingG < 1000) {
                pendingG = 0;
                handlers.dashboard();
            } else if (k === 'n' && handlers.create) {
                e.preventDefault();
                handlers.create();
            }
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    }, [handlers]);
}
