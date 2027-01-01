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

// mayLeave asks about unsaved work, if there is any, and tells whether it may
// go.
export const mayLeave = () => !leaveGuard || leaveGuard();

// leaving is set once the user has said yes to a move the browser would ask
// about again.
let leaving = false;

// leaveBy does something on the server that ends this page: another tenant,
// signing out. It asks about unsaved work before it does so. By the time the
// browser asks it is done, and a form that stayed would be saved into the
// other tenant. work answers where to go, or nothing to load the page again.
export async function leaveBy(work: () => Promise<{ redirect?: string }>): Promise<boolean> {
    if (!mayLeave()) return false;
    leaving = true;
    try {
        const { redirect } = await work();
        if (redirect) window.location.assign(redirect);
        else window.location.reload();
        return true;
    } catch (err) {
        leaving = false;
        throw err;
    }
}

// holding is how many forms on the page have unsaved changes: an app's own
// page may have several.
let holding = 0;

// useUnsavedGuard asks before unsaved changes are left, in the panel and by
// the browser tab.
export function useUnsavedGuard(dirty: boolean) {
    useEffect(() => {
        if (!dirty) return;
        holding++;
        setLeaveGuard(() => window.confirm(t.leaveUnsaved));
        const onUnload = (e: BeforeUnloadEvent) => {
            if (!leaving) e.preventDefault();
        };
        window.addEventListener('beforeunload', onUnload);
        return () => {
            holding--;
            if (holding === 0) setLeaveGuard(null);
            window.removeEventListener('beforeunload', onUnload);
        };
    }, [dirty]);
}

// left is what had the focus as the panel moved to another page, until that
// page's title is there to take it.
let left: Element | null | undefined;

// opened is the address that was opened from the page Back has returned to,
// and '' after any other move. Each entry of the browser's history keeps its
// own, so a list finds its record again however many pages came after it.
let opened = '';

export const openedFromHere = () => opened;

const leaves = (from: string, to: string) => new URL(from).pathname !== new URL(to).pathname;

// arrive gives the focus to the title of the page just moved to. Not on the
// first load, which the browser announces itself, and not from someone who
// has already gone on: in the page, or in a dialog. After Back a list gives
// it to the row it had opened; whoever did not wait for the rows may be
// anywhere by then, the menu too.
export function arrive(title: HTMLElement | null, row?: HTMLElement | null) {
    if (left === undefined) return;
    const now = document.activeElement;
    const busy = now !== left && now?.closest(opened ? 'body *' : 'main, dialog[open], [role=dialog]');
    left = undefined;
    if (busy) return;
    if (row) row.focus();
    else title?.focus({ preventScroll: true });
}

export function useLocation(): [URL, (to: string, replace?: boolean) => void] {
    const [url, setURL] = useState(() => new URL(window.location.href));
    // The address of what is on the screen: by the time the panel hears of
    // a Back, the browser's own is already the other page's.
    const shown = useRef(window.location.href);

    useEffect(() => {
        const onPop = (e: PopStateEvent) => {
            // Back/forward cannot be cancelled, only undone.
            if (!mayLeave()) {
                window.history.pushState(null, '', shown.current);
                return;
            }
            leaveGuard = null;
            if (leaves(shown.current, window.location.href)) {
                left = document.activeElement;
                opened = typeof e.state?.opened === 'string' ? e.state.opened : '';
            }
            shown.current = window.location.href;
            setURL(new URL(shown.current));
        };
        window.addEventListener('popstate', onPop);
        return () => window.removeEventListener('popstate', onPop);
    }, []);

    const navigate = useCallback((to: string, replace = false) => {
        if (!mayLeave()) return;
        leaveGuard = null;
        if (replace) {
            window.history.replaceState(null, '', to);
        } else {
            window.history.replaceState({ opened: to.split('?')[0] }, '');
            window.history.pushState(null, '', to);
        }
        if (leaves(shown.current, window.location.href)) {
            left = document.activeElement;
            opened = '';
        }
        shown.current = window.location.href;
        setURL(new URL(shown.current));
    }, []);

    return [url, navigate];
}
