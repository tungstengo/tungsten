// A value changed right in a list shows there at once, before the server has
// answered. Only its own cell is written, and only that is put back when the
// server refuses: other rows may have been saved meanwhile.
import type { ListPage, Row } from './api';

// withCell is the page with one value of one record changed.
export function withCell(page: ListPage | undefined, id: Row['id'], name: string, value: unknown): ListPage | undefined {
    return page && { ...page, data: page.data.map((r) => (r.id === id ? { ...r, [name]: value } : r)) };
}

// withoutCell takes a refused value out again. A list that was read since
// holds the stored one already, and keeps it.
export function withoutCell(page: ListPage | undefined, id: Row['id'], name: string, refused: unknown, was: unknown): ListPage | undefined {
    const row = page?.data.find((r) => r.id === id);
    return row && row[name] === refused ? withCell(page, id, name, was) : page;
}
