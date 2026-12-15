import { describe, expect, it } from 'vite-plus/test';

import { ago, chips, filtersFrom, refetchData, withFilter } from './task-query';

describe('filtersFrom', () => {
    it('reads the names the bar sets and leaves out the rest and the empty ones', () => {
        expect(filtersFrom('?status=ready&lane=&cursor=abc&q=deploy')).toEqual({ status: 'ready', q: 'deploy' });
        expect(filtersFrom('')).toEqual({});
    });
});

describe('refetchData', () => {
    it('asks for the rows on screen once Load more passed the first page, at most one full page', () => {
        expect(refetchData(0)).toEqual({});
        expect(refetchData(50)).toEqual({});
        expect(refetchData(75)).toEqual({ limit: 75 });
        expect(refetchData(400)).toEqual({ limit: 200 });
    });
});

describe('withFilter', () => {
    it('sets a value and removes the name for an empty one, leaving the input alone', () => {
        const f = { status: 'ready' };
        expect(withFilter(f, 'lane', 'opus')).toEqual({ status: 'ready', lane: 'opus' });
        expect(withFilter(f, 'status', '')).toEqual({});
        expect(f).toEqual({ status: 'ready' });
    });
});

describe('chips', () => {
    it('O02_AC1 names each active filter in words, in the bar order', () => {
        expect(chips({ q: 'x', status: 'ready', sort: '-updated_at', include_closed: 'true' })).toEqual([
            { name: 'status', text: 'Status: ready', unknown: false },
            { name: 'include_closed', text: 'Closed too', unknown: false },
            { name: 'sort', text: 'Sort: Last change', unknown: false },
            { name: 'q', text: 'Search: x', unknown: false },
        ]);
    });

    it('O02_AC4 a filter value that no longer exists is shown as unknown and stays removable', () => {
        expect(chips({ tag: 'gone', lane: 'opus' }, { tag: ['ui'], lane: ['opus'] })).toEqual([
            { name: 'lane', text: 'Lane: opus', unknown: false },
            { name: 'tag', text: 'Tag: gone (unknown)', unknown: true },
        ]);
    });
});

describe('ago', () => {
    const now = new Date('2026-12-15T12:00:00Z');
    it('says minutes, then hours, then days', () => {
        expect(ago('2026-12-15T11:57:30Z', now)).toBe('2 min');
        expect(ago('2026-12-15T09:00:00Z', now)).toBe('3 h');
        expect(ago('2026-12-12T12:00:00Z', now)).toBe('3 d');
        expect(ago(null, now)).toBe('');
    });
});
