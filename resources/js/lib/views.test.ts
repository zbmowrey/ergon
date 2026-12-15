import { describe, expect, it } from 'vite-plus/test';

import { canonical, isModified, kindOf, openedFrom, queryOf, type SavedView } from './views';

const view = (o: Partial<SavedView> = {}): SavedView => ({
    id: '1',
    slug: 'a',
    name: 'A',
    kind: 'list',
    query: 'tag=x&sort=-created_at',
    position: 0,
    is_default: false,
    builtin: false,
    version: 1,
    ...o,
});

describe('saved views in an address', () => {
    it('O12_AC1 opens from the v word and compares the filters, not their order', () => {
        const v = view();
        expect(openedFrom([v], '?tag=x&v=a')).toBe(v);
        expect(openedFrom([v], '?tag=x&v=gone')).toBeUndefined();
        expect(isModified(v, '/tasks', '?sort=-created_at&tag=x&v=a&task=ERG-1')).toBe(false);
    });

    it('O12_AC1 says modified once a filter or the page differs', () => {
        const v = view();
        expect(isModified(v, '/tasks', '?tag=x&v=a')).toBe(true);
        expect(isModified(v, '/tasks', '?tag=y&sort=-created_at&v=a')).toBe(true);
        expect(isModified(v, '/board', '?tag=x&sort=-created_at&v=a')).toBe(true);
    });

    it('O19_AC2 saves the query without the view word, the open task and the cursor', () => {
        expect(queryOf('?tag=x&v=a&task=ERG-1&cursor=zz&sort=due_at')).toBe('tag=x&sort=due_at');
        expect(canonical('b=2&a=1&v=q')).toBe('a=1&b=2');
        expect(kindOf('/board')).toBe('board');
        expect(kindOf('/settings')).toBeUndefined();
    });
});
