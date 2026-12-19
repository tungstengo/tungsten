// Money travels in minor units (cents): 1250 with EUR is €12.50. The
// currency's own number of decimals comes from Intl, as on the server
// (column.MinorDigits).

import { locale } from './i18n';

const formats = new Map<string, Intl.NumberFormat>();

function formatOf(currency: string, whole = false): Intl.NumberFormat {
    const key = whole ? `${currency}/whole` : currency;
    let f = formats.get(key);
    if (!f) {
        const digits = whole ? { minimumFractionDigits: 0, maximumFractionDigits: 0 } : {};
        try {
            f = new Intl.NumberFormat(locale, { style: 'currency', currency, ...digits });
        } catch {
            f = new Intl.NumberFormat(locale, whole ? digits : { minimumFractionDigits: 2, maximumFractionDigits: 2 });
        }
        formats.set(key, f);
    }
    return f;
}

export function minorDigits(currency: string): number {
    return formatOf(currency).resolvedOptions().maximumFractionDigits ?? 2;
}

// formatMoney writes minor units as the currency does: "€12.50"; whole,
// rounded to whole amounts: "€13".
export function formatMoney(minor: unknown, currency = 'USD', whole = false): string {
    const n = Number(minor);
    if (minor === null || minor === undefined || minor === '' || Number.isNaN(n)) return '';
    return formatOf(currency, whole).format(n / 10 ** minorDigits(currency));
}

// amountText is minor units as an editable amount, "12.50", with the
// locale's decimal mark.
export function amountText(minor: unknown, currency = 'USD'): string {
    const n = Number(minor);
    if (minor === null || minor === undefined || minor === '' || Number.isNaN(n)) return '';
    const digits = minorDigits(currency);
    return new Intl.NumberFormat(locale, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false }).format(n / 10 ** digits);
}

// toMinor reads what the user typed into minor units, or returns the text
// as it is so the server can say what is wrong with it.
export function toMinor(text: string, currency = 'USD'): number | string | null {
    const s = text.trim();
    if (s === '') return null;
    const digits = minorDigits(currency);
    const normal = s.replace(/[\s'_]/g, '');
    const m = /^([+-]?)(\d*)(?:[.,](\d*))?$/.exec(normal);
    if (!m || (m[2] === '' && !m[3]) || (m[3] ?? '').length > digits) return s;
    const minor = Number((m[2] || '0') + (m[3] ?? '').padEnd(digits, '0'));
    return m[1] === '-' ? -minor : minor;
}

// currencySymbol is the symbol shown beside the input: "€".
export function currencySymbol(currency: string): string {
    return formatOf(currency).formatToParts(0).find((p) => p.type === 'currency')?.value ?? currency;
}
