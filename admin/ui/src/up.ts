// upFrom is where a page that is gone leads: /admin/r/{slug}/{id}/edit to
// /admin/r/{slug}, a custom page to the panel's start, anything else one
// level up. It does not use the browser's history: a record opened in a new
// tab has none.
export function upFrom(pathname: string): string {
    const r = pathname.indexOf('/r/');
    if (r >= 0) return `${pathname.slice(0, r)}/r/${pathname.slice(r + 3).split('/')[0]}`;
    const p = pathname.indexOf('/p/');
    if (p >= 0) return pathname.slice(0, p) || '/';
    return pathname.replace(/\/[^/]+\/?$/, '') || '/';
}
