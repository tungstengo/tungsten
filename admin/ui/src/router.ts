// A small history router: the panel has few screens and needs no library.

import { useCallback, useEffect, useRef, useState } from 'react';

import { t } from './i18n';

// A page with unsaved work sets a leave guard: it is asked before any move
// within the panel, and returns whether to go.
let leaveGuard: (() => boolean) | null = null;

export function setLeaveGuard(guard: (() => boolean) | null) {
    leaveGuard = guard;
}

// hasUnsaved reports whether the page holds work that leaving would lose.
export const hasUnsaved = () => leaveGuard !== null;

// useUnsavedGuard asks before unsaved changes are left, in the panel and by
// the browser tab.
export function useUnsavedGuard(dirty: boolean) {
    useEffect(() => {
        if (!dirty) return;
        setLeaveGuard(() => window.confirm(t.leaveUnsaved));
        const onUnload = (e: BeforeUnloadEvent) => e.preventDefault();
        window.addEventListener('beforeunload', onUnload);
        return () => {
            setLeaveGuard(null);
            window.removeEventListener('beforeunload', onUnload);
        };
    }, [dirty]);
}

// left is what had the focus as the panel moved to another page, until that
// page's title is there to take it.
let left: Element | null | undefined;

const leaves = (from: string, to: string) => new URL(from).pathname !== new URL(to).pathname;

// arrive gives the focus to the title of the page just moved to. Not on the
// first load, which the browser announces itself, and not from someone who
// has already gone on: in the page, or in a dialog.
export function arrive(title: HTMLElement | null) {
    if (left === undefined) return;
    const now = document.activeElement;
    const busy = now !== left && now?.closest('main, dialog[open], [role=dialog]');
    left = undefined;
    if (!busy) title?.focus({ preventScroll: true });
}

export function useLocation(): [URL, (to: string, replace?: boolean) => void] {
    const [url, setURL] = useState(() => new URL(window.location.href));
    // The address of what is on the screen: by the time the panel hears of
    // a Back, the browser's own is already the other page's.
    const shown = useRef(window.location.href);

    useEffect(() => {
        const onPop = () => {
            // Back/forward cannot be cancelled, only undone.
            if (leaveGuard && !leaveGuard()) {
                window.history.pushState(null, '', shown.current);
                return;
            }
            leaveGuard = null;
            if (leaves(shown.current, window.location.href)) left = document.activeElement;
            shown.current = window.location.href;
            setURL(new URL(shown.current));
        };
        window.addEventListener('popstate', onPop);
        return () => window.removeEventListener('popstate', onPop);
    }, []);

    const navigate = useCallback((to: string, replace = false) => {
        if (leaveGuard && !leaveGuard()) return;
        leaveGuard = null;
        if (replace) {
            window.history.replaceState(null, '', to);
        } else {
            window.history.pushState(null, '', to);
        }
        if (leaves(shown.current, window.location.href)) left = document.activeElement;
        shown.current = window.location.href;
        setURL(new URL(shown.current));
    }, []);

    return [url, navigate];
}
