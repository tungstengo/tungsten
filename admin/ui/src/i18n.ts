// Interface text, one file per language in ./locales. English is the base:
// every other language has each of its keys (Dict), so a key added to
// English fails the build until each language has it.

import { match as matchTag } from './language';
import { ar } from './locales/ar';
import { de } from './locales/de';
import { en, type Dict } from './locales/en';
import { es } from './locales/es';
import { fr } from './locales/fr';
import { ptBR } from './locales/pt-BR';
import { tr } from './locales/tr';

// languages are the panel's own languages, each with its name in itself
// for the user menu.
export const languages = [
    { code: 'en', name: 'English', dict: en },
    { code: 'ar', name: 'العربية', dict: ar },
    { code: 'de', name: 'Deutsch', dict: de },
    { code: 'es', name: 'Español', dict: es },
    { code: 'fr', name: 'Français', dict: fr },
    { code: 'pt-BR', name: 'Português (Brasil)', dict: ptBR },
    { code: 'tr', name: 'Türkçe', dict: tr },
] as const;

export type Locale = (typeof languages)[number]['code'];

const codes = languages.map((l) => l.code);
const match = (tag: string | null | undefined) => matchTag(tag, codes);

// The server picks the language, so that its own words are in it too, and
// the page carries it: the user's pick from the user menu (a cookie), else
// Config.Locale, else the app's own language.
const page = document.getElementById('admin')?.dataset;
export const locale: Locale = match(page?.locale) ?? 'en';

// remember keeps the user's pick for a year in the cookie the server reads
// (localeCookie in locale.go), on the panel's own path.
function remember(next: Locale) {
    document.cookie = `admin_locale=${next}; path=${page?.path || '/'}; max-age=${365 * 24 * 60 * 60}; samesite=lax`;
}

export function setLocale(next: Locale) {
    remember(next);
    window.location.reload();
}

// A pick made before the server knew of it is in localStorage: it moves to
// the cookie once. Removed first, so that a browser without cookies does not
// reload for ever.
try {
    const old = match(localStorage.getItem('admin:locale'));
    localStorage.removeItem('admin:locale');
    if (old && !document.cookie.includes('admin_locale=')) {
        remember(old);
        if (old !== locale) window.location.reload();
    }
} catch {
    // Without storage there is no old pick.
}

export const t: Dict = languages.find((l) => l.code === locale)!.dict;

// dir is the language's writing direction: Arabic reads right to left.
export const dir: 'ltr' | 'rtl' = locale === 'ar' ? 'rtl' : 'ltr';
