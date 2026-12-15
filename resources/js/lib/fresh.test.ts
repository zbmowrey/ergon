import { describe, expect, it } from 'vite-plus/test';

import { changedIds } from './fresh';

describe('changedIds', () => {
    it('names the rows whose signature changed', () => {
        const seen = new Map([
            ['a', 'ready'],
            ['b', 'inbox'],
        ]);
        const now = new Map([
            ['a', 'blocked'],
            ['b', 'inbox'],
        ]);
        expect(changedIds(seen, now)).toEqual(['a']);
    });

    it('does not name a row it had not seen: a first page, a filter or Load more is not a change', () => {
        expect(changedIds(new Map(), new Map([['a', 'ready']]))).toEqual([]);
        expect(
            changedIds(
                new Map([['a', 'ready']]),
                new Map([
                    ['a', 'ready'],
                    ['c', 'inbox'],
                ]),
            ),
        ).toEqual([]);
    });
});
