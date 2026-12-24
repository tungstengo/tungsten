import './styles.css';

import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

import { ApiError, alive, primeList } from './api';
import { App } from './App';
import { dir, locale } from './i18n';
import { installAdmin, onCaughtError } from './extensions';
import { watchIdle } from './idle';
import { hasUnsaved } from './router';
import { applyAppearance, storedAppearance } from './theme';

// The page applied the user's picks before the first paint; this keeps the
// attributes in step if storage was unavailable then.
applyAppearance(storedAppearance());
document.documentElement.lang = locale;
document.documentElement.dir = dir;
// The app's scripts (Config.Scripts) load after this one and register
// their components on window.Admin; rendering waits for them so a custom
// field does not flash its built-in input first.
const root = document.getElementById('admin')!;
const path = root.dataset.path ?? '/admin';
installAdmin(locale, path);

// A 401 means the session ended (signed out elsewhere, expired): go to the
// login page and come back to this page afterwards. A page with unsaved work
// stays, and its save says what happened (sessionExpired): going would lose
// what was typed.
const toLogin = (error: Error) => {
    if (error instanceof ApiError && error.status === 401 && !hasUnsaved() && !window.location.pathname.endsWith('/login')) {
        const here = window.location.pathname + window.location.search;
        const data = error.data as { two_factor?: boolean; idle?: boolean } | undefined;
        const code = data?.two_factor ? 'two_factor=1&' : data?.idle ? 'idle=1&' : '';
        window.location.assign(`${path}/login?${code}next=${encodeURIComponent(here)}`);
    }
};

const queries = new QueryClient({
    queryCache: new QueryCache({ onError: toLogin }),
    mutationCache: new MutationCache({ onError: toLogin }),
    defaultOptions: {
        queries: {
            staleTime: 10_000,
            refetchOnWindowFocus: false,
            retry: (count, error) => !(error instanceof ApiError && error.status < 500) && count < 1,
        },
    },
});

// The page arrives with the menu and the user (data-boot), so the first
// screen asks only for its own data.
if (root.dataset.boot) {
    // A signed-in page: with Config.IdleTimeout, follow the user's activity.
    const idle = Number(root.dataset.idle);
    if (idle > 0) watchIdle(idle, hasUnsaved, () => alive(path), toLogin);
    try {
        const boot = JSON.parse(root.dataset.boot) as { schema: unknown; me: unknown; list?: Parameters<typeof primeList>[0] };
        queries.setQueryData(['schema'], boot.schema);
        queries.setQueryData(['me'], boot.me);
        if (boot.list) primeList(boot.list);
    } catch {
        // A broken boot payload only costs the requests it would have saved.
    }
    delete root.dataset.boot;
}

const render = () =>
    createRoot(root, { onCaughtError }).render(
        <StrictMode>
            <QueryClientProvider client={queries}>
                <App path={path} brand={root.dataset.brand ?? 'Admin'} />
            </QueryClientProvider>
        </StrictMode>,
    );
if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', render, { once: true });
else render();
