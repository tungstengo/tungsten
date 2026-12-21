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

// The user's pick from the user menu wins; then the app's Config.Locale
// ("en" by default, a language code, or "auto" for the browser's
// languages in their order), else English.
const configured = document.getElementById('admin')?.dataset.locale ?? 'en';
const picked = (() => {
    try {
        return localStorage.getItem('admin:locale');
    } catch {
        return null;
    }
})();
const browser = () => (navigator.languages?.length ? navigator.languages : [navigator.language]).map(match).find(Boolean);
export const locale: Locale = match(picked) ?? (configured === 'auto' ? browser() : match(configured)) ?? 'en';

export function setLocale(next: Locale) {
    try {
        localStorage.setItem('admin:locale', next);
    } catch {
        // Without storage the choice cannot outlive the reload.
    }
    window.location.reload();
}

export const t: Dict = languages.find((l) => l.code === locale)!.dict;

// dir is the language's writing direction: Arabic reads right to left.
export const dir: 'ltr' | 'rtl' = locale === 'ar' ? 'rtl' : 'ltr';
