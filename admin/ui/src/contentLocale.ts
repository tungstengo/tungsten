// The content language: which language of a Translatable value the panel
// shows and edits. It follows the panel's own language when the app has
// content in it, else the first of Config.Locales; the form's switcher
// changes it for every page at once, until the page reloads.

import { useSyncExternalStore } from 'react';

import { locale as uiLocale } from './i18n';

let locales: string[] = [];
let current = '';
const listeners = new Set<() => void>();

export function setContentLocales(list: string[]) {
    locales = list;
    if (!locales.includes(current)) current = locales.includes(uiLocale) ? uiLocale : (locales[0] ?? '');
    listeners.forEach((l) => l());
}

export function setContentLocale(l: string) {
    current = l;
    listeners.forEach((fn) => fn());
}

export function useContentLocale(): { current: string; locales: string[]; fallback: string } {
    const value = useSyncExternalStore(
        (fn) => {
            listeners.add(fn);
            return () => listeners.delete(fn);
        },
        () => current,
    );
    return { current: value, locales, fallback: locales[0] ?? '' };
}

// isTranslations tells a Translatable value (an object of locale → text)
// from any other value.
export function isTranslations(v: unknown): v is Record<string, string> {
    return typeof v === 'object' && v !== null && !Array.isArray(v) && Object.values(v).every((x) => typeof x === 'string');
}

// pick reads a Translatable value in a language, else the default one, else
// any it has.
export function pick(v: Record<string, string>, lang: string, fallback: string): string {
    return v[lang] || v[fallback] || Object.values(v).find(Boolean) || '';
}

// textOf is a value as one line of text, a Translatable one in the content
// language, for titles and other places outside a component.
export function textOf(v: unknown): string {
    if (v === null || v === undefined) return '';
    return isTranslations(v) ? pick(v, current, locales[0] ?? '') : String(v);
}

