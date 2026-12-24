// The record whose page a related list, or a new record's form, was opened
// from, and the column that points at it: two lists on one page may show the
// same resource by different columns.

export interface ParentRef {
    slug: string;
    id: string;
    foreignKey: string;
}

// setParent names the parent on a request.
export function setParent(q: URLSearchParams, parent: ParentRef) {
    q.set('parent', parent.slug);
    q.set('parent_id', parent.id);
    q.set('parent_by', parent.foreignKey);
}

// parentParam and parentIn carry the parent in the address of the page with
// a new record's form, as one parameter no field can be named after.
export const parentParam = (parent: ParentRef) => [parent.slug, parent.id, parent.foreignKey].map(encodeURIComponent).join('/');

export function parentIn(search: string): ParentRef | undefined {
    const parts = new URLSearchParams(search).get('_parent')?.split('/') ?? [];
    if (parts.length !== 3 || parts.includes('')) return undefined;
    const [slug, id, foreignKey] = parts.map(decode);
    return { slug, id, foreignKey };
}

// decode leaves a text that is not a valid escape as it is.
function decode(s: string): string {
    try {
        return decodeURIComponent(s);
    } catch {
        return s;
    }
}
