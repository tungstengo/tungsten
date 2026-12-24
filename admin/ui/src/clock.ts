// A date and time is one moment. The server sends and takes it in UTC; the
// user reads and types it on their own clock, as the lists show it.

const zoned = /T.*(?:Z|[+-]\d{2}:?\d{2})$/i;

const pad = (n: number, width = 2) => String(n).padStart(width, '0');

// momentOf is v as a moment in UTC. A time without a zone, typed into the
// box, a Default or a link's, is on the user's clock, and a day alone is its
// start there. What names its zone stays as the server wrote it, to the
// second: a save that did not touch it changes nothing.
export function momentOf(v: unknown): string {
    const text = v === null || v === undefined ? '' : String(v).trim();
    if (text === '' || zoned.test(text)) return text;
    const date = new Date(/^\d{4}-\d{2}-\d{2}$/.test(text) ? `${text}T00:00` : text.replace(' ', 'T'));
    return Number.isNaN(date.getTime()) ? text : date.toISOString().replace('.000Z', 'Z');
}

// clockOf is a moment as a datetime-local box takes it, on the user's clock:
// "2026-12-24T10:20"; "" for what is none.
export function clockOf(v: unknown): string {
    const text = momentOf(v);
    const date = new Date(text);
    if (text === '' || Number.isNaN(date.getTime()) || date.getFullYear() < 0) return '';
    return `${pad(date.getFullYear(), 4)}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}
