// A list's page, sort, search and filters. The resource page keeps them in
// the URL, so links, reloads and the back button keep them; a list embedded
// on a detail page keeps them in memory, so it does not fight the page's URL.

import { useState } from 'react';

import { filterParam, filtersFrom } from './api';
import type { FilterValues } from './Filters';

export interface ListState {
    page: number;
    trashed: boolean;
    tab: string;
    sort: string;
    search: string;
    filters: FilterValues;
    set: (next: Partial<{ page: number; sort: string; search: string; trashed: boolean; tab: string }>, replace?: boolean) => void;
    setFilters: (next: FilterValues) => void;
}

export function useURLListState(url: URL, navigate: (to: string, replace?: boolean) => void, base: string): ListState {
    const q = url.searchParams;
    const go = (params: URLSearchParams, replace = false) => {
        const qs = params.toString();
        navigate(`${base}${qs ? `?${qs}` : ''}`, replace);
    };

    return {
        page: Math.max(1, Number(q.get('page')) || 1),
        trashed: q.get('trashed') === '1',
        tab: q.get('tab') ?? '',
        sort: q.get('sort') ?? '',
        search: q.get('search') ?? '',
        filters: filtersFrom(q),
        set: (next, replace) => {
            const params = new URLSearchParams(url.search);
            for (const [k, v] of Object.entries(next)) {
                if (v === '' || v === 1 || v === undefined || v === false) params.delete(k);
                else params.set(k, v === true ? '1' : String(v));
            }
            go(params, replace);
        },
        setFilters: (next) => {
            const params = new URLSearchParams(url.search);
            // eslint-disable-next-line unicorn/no-useless-spread -- the copy is needed: deleting while iterating params.keys() skips keys
            for (const key of [...params.keys()]) if (key.startsWith('filter[')) params.delete(key);
            for (const [k, v] of Object.entries(next)) params.set(filterParam(k), v);
            params.delete('page');
            go(params);
        },
    };
}

export function useLocalListState(): ListState {
    const [state, setState] = useState({ page: 1, trashed: false, tab: '', sort: '', search: '', filters: {} as FilterValues });
    return {
        ...state,
        set: (next) => setState((s) => ({ ...s, ...next })),
        setFilters: (filters) => setState((s) => ({ ...s, filters, page: 1 })),
    };
}
