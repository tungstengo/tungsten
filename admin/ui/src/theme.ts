// Appearance: three independent choices, each an attribute on <html> that
// the stylesheets read.
//   mode     data-mode     system (the OS's), light or dark
//   theme    data-theme    a theme's name (themes.css, or a linked sheet)
//   density  data-density  comfortable or compact
// The app's defaults arrive on <html> as data-default-theme and
// data-default-density; the user's picks are kept in localStorage, and a
// small script in the page applies them before the first paint.

export type Mode = 'system' | 'light' | 'dark';
export type Density = 'comfortable' | 'compact';

export interface Appearance {
    mode: Mode;
    theme: string;
    density: Density;
}

const keys = { mode: 'admin:mode', theme: 'admin:theme', density: 'admin:density' } as const;
const root = () => document.documentElement;

export function defaults(): { theme: string; density: Density } {
    return {
        theme: root().dataset.defaultTheme || 'classic',
        density: root().dataset.defaultDensity === 'compact' ? 'compact' : 'comfortable',
    };
}

function read(key: string): string | null {
    try {
        return localStorage.getItem(key);
    } catch {
        return null;
    }
}

export function storedAppearance(): Appearance {
    const d = defaults();
    const mode = read(keys.mode);
    const density = read(keys.density);
    return {
        mode: mode === 'light' || mode === 'dark' ? mode : 'system',
        theme: read(keys.theme) || d.theme,
        density: density === 'compact' || density === 'comfortable' ? density : d.density,
    };
}

export function applyAppearance(a: Appearance) {
    const el = root();
    if (a.mode === 'system') delete el.dataset.mode;
    else el.dataset.mode = a.mode;
    el.dataset.theme = a.theme;
    el.dataset.density = a.density;
}

// saveAppearance keeps what differs from the app's defaults, so a later
// change of the defaults reaches users who never picked.
export function saveAppearance(a: Appearance) {
    const d = defaults();
    const put = (key: string, value: string, fallback: string) => {
        try {
            if (value === fallback) localStorage.removeItem(key);
            else localStorage.setItem(key, value);
        } catch {
            // The pick still applies until the page reloads.
        }
    };
    put(keys.mode, a.mode, 'system');
    put(keys.theme, a.theme, d.theme);
    put(keys.density, a.density, d.density);
    applyAppearance(a);
}

// forgetMissingTheme drops a stored theme the panel no longer offers (a
// plugin was removed), back to the app's default.
export function forgetMissingTheme(available: string[]) {
    const a = storedAppearance();
    if (available.length > 0 && !available.includes(a.theme)) {
        saveAppearance({ ...a, theme: defaults().theme });
    }
}
