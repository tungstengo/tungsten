// What a form's user changed: a save sends every field, so the server can
// check them all, and names the changed ones, which alone it writes.

export function changedFields(before: Record<string, unknown> | undefined, now: Record<string, unknown>): string[] {
    return Object.keys(now).filter((name) => !same(before?.[name], now[name]));
}

// same compares two values of a form. No value, null and an empty text are
// all an empty input, and a number is what it reads as.
function same(a: unknown, b: unknown): boolean {
    if (Array.isArray(a) && Array.isArray(b)) return a.length === b.length && a.every((v, i) => same(v, b[i]));
    if (isObject(a) && isObject(b)) return [...new Set([...Object.keys(a), ...Object.keys(b)])].every((k) => same(a[k], b[k]));
    if (isObject(a) || isObject(b) || Array.isArray(a) || Array.isArray(b)) return a === b;
    return String(a ?? '') === String(b ?? '');
}

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
