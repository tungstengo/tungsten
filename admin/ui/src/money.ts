// Money travels in minor units (cents): 1250 with EUR is €12.50. How many
// decimals a currency has is the server's to say, not the browser's: Intl
// gives the forint none and the server two, and browsers differ from each
// other, so an amount would be worth something else in each of them.

import { locale } from './i18n';
import { decimalMark, typedNumber } from './numbers';

const formats = new Map<string, Intl.NumberFormat>();

function formatOf(currency: string, digits: number): Intl.NumberFormat {
    const key = `${currency}/${digits}`;
    let f = formats.get(key);
    if (!f) {
        const shown = { minimumFractionDigits: digits, maximumFractionDigits: digits };
        try {
            f = new Intl.NumberFormat(locale, { style: 'currency', currency, ...shown });
        } catch {
            f = new Intl.NumberFormat(locale, shown);
        }
        formats.set(key, f);
    }
    return f;
}

// The currencies without two decimals: the twin of MinorDigits in
// internal/def/text.go (a test compares them).
const none = new Set(['BIF', 'CLP', 'DJF', 'GNF', 'ISK', 'JPY', 'KMF', 'KRW', 'PYG', 'RWF', 'UGX', 'UYI', 'VND', 'VUV', 'XAF', 'XOF', 'XPF']);
const three = new Set(['BHD', 'IQD', 'JOD', 'KWD', 'LYD', 'OMR', 'TND']);

export function minorDigits(currency: string): number {
    const code = currency.toUpperCase();
    return none.has(code) ? 0 : three.has(code) ? 3 : 2;
}

// digitsFor is how many decimals an amount shows: the currency's, but none
// for a whole amount in one that people write without, "HUF 125,000".
function digitsFor(minor: number, currency: string): number {
    const digits = minorDigits(currency);
    return minor % 10 ** digits === 0 && writtenWhole(currency) ? 0 : digits;
}

const wholes = new Map<string, boolean>();

function writtenWhole(currency: string): boolean {
    let whole = wholes.get(currency);
    if (whole === undefined) {
        try {
            whole = new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits === 0;
        } catch {
            whole = false;
        }
        wholes.set(currency, whole);
    }
    return whole;
}

// formatMoney writes minor units as the currency does: "€12.50"; whole,
// rounded to whole amounts: "€13".
export function formatMoney(minor: unknown, currency = 'USD', whole = false): string {
    const n = Number(minor);
    if (minor === null || minor === undefined || minor === '' || Number.isNaN(n)) return '';
    return formatOf(currency, whole ? 0 : digitsFor(n, currency)).format(n / 10 ** minorDigits(currency));
}

// amountText is minor units as an editable amount, "12.50", with the
// locale's decimal mark and Western digits, which every keyboard types.
export function amountText(minor: unknown, currency = 'USD'): string {
    const n = Number(minor);
    if (minor === null || minor === undefined || minor === '' || Number.isNaN(n)) return '';
    const digits = digitsFor(n, currency);
    return new Intl.NumberFormat(locale, { minimumFractionDigits: digits, maximumFractionDigits: digits, useGrouping: false, numberingSystem: 'latn' })
        .format(n / 10 ** minorDigits(currency));
}

// toMinor reads what the user typed into minor units, or returns the text
// as it is so the server can say what is wrong with it. mark is the decimal
// one of the text: the user's language's, or "." for text from the address.
// It decides only where three decimals are possible: "25,000" in dinar is
// twenty-five thousand in English and 25 in German.
export function toMinor(text: string, currency = 'USD', mark = decimalMark): number | string | null {
    const s = text.replace(/[\u200e\u200f\u061c]/g, '').trim(); // marks that only set the direction: Arabic writes one before a minus
    if (s === '') return null;
    const digits = minorDigits(currency);
    // Arabic and Persian keyboards type their own digits and decimal mark.
    const normal = (digits === 3 ? typedNumber(s, mark) : s)
        .replace(/[\s'_\u066c]/g, '')
        .replace(/[\u0660-\u0669]/g, (d) => String(d.charCodeAt(0) - 0x0660))
        .replace(/[\u06f0-\u06f9]/g, (d) => String(d.charCodeAt(0) - 0x06f0))
        .replace(/\u066b/g, '.');
    const m = /^([+-]?)(\d*)(?:[.,](\d*))?$/.exec(normal);
    if (!m || (m[2] === '' && !m[3]) || (m[3] ?? '').length > digits) return s;
    const minor = Number((m[2] || '0') + (m[3] ?? '').padEnd(digits, '0'));
    return m[1] === '-' ? -minor : minor;
}

// amountParam is what the user typed as the address writes it, "1234.50",
// the same in every language; text that is no amount goes as it is.
export function amountParam(text: string, currency = 'USD', mark = decimalMark): string {
    const minor = toMinor(text, currency, mark);
    const digits = minorDigits(currency);
    return typeof minor === 'number' ? (minor / 10 ** digits).toFixed(digits) : (minor ?? '');
}

// currencySymbol is the symbol shown beside the input: "€".
export function currencySymbol(currency: string): string {
    return formatOf(currency, 0).formatToParts(0).find((p) => p.type === 'currency')?.value ?? currency;
}
