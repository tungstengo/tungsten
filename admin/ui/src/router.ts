// A small history router: the panel has few screens and needs no library.

import { useCallback, useEffect, useState } from 'react';

// A page with unsaved work sets a leave guard: it is asked before any move
// within the panel, and returns whether to go.
let leaveGuard: (() => boolean) | null = null;

export function setLeaveGuard(guard: (() => boolean) | null) {
    leaveGuard = guard;
}

export function useLocation(): [URL, (to: string, replace?: boolean) => void] {
    const [url, setURL] = useState(() => new URL(window.location.href));

    useEffect(() => {
        let shown = window.location.href;
        const onPop = () => {
            // Back/forward cannot be cancelled, only undone...
            if (leaveGuard && !leaveGuard()) {
                window.history.pushState(null, '', shown);
                return;
            }
            leaveGuard = null;
            shown = window.location.href;
            setURL(new URL(shown));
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
        setURL(new URL(window.location.href));
    }, []);

    return [url, navigate];
}
