// Searching a list the browser already holds, in either case and in any
// language's browser. toLocaleLowerCase would follow the browser: a Turkish
// one lowers "Invoices" to "ınvoices", which "invoices" is not in, and an
// English one lowers "İptal" to an i with a dot above it.

// What each of the four letters i finds, as the server's searches do (see
// internal/lg/letters.go). A capital I is that of i and of ı; those two stay
// two letters (kır, kir).
const twins: Record<string, string> = { i: '[iIİ]', ı: '[ıI]', I: '[iıIİ]', İ: '[iIİ]' };

const lower = (s: string) => s.replace(/[^iıIİ]+/g, (part) => part.toLowerCase());

// finder returns whether a text holds what the user typed.
export function finder(typed: string): (text: string) => boolean {
    const pattern = lower(typed.trim())
        .replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
        .replace(/[iıIİ]/g, (c) => twins[c]!);
    const at = new RegExp(pattern);
    return (text) => at.test(lower(text));
}
