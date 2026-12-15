import { describe, expect, it } from 'vite-plus/test';

import { movedMarks, movedWords } from './moved';

const p = (id: string, priority = 'normal') => ({ id, priority });

describe('movedMarks', () => {
    it('O11_AC1 marks the row that moved up or down, not the rows it passed', () => {
        const before = [p('a'), p('b'), p('c'), p('d')];
        expect(movedMarks(before, [p('a'), p('d'), p('b'), p('c')])).toEqual(new Map([['d', 'up']]));
        expect(movedMarks(before, [p('b'), p('c'), p('a'), p('d')])).toEqual(new Map([['a', 'down']]));
        expect(movedWords('up')).toBe('↑ moved up');
        expect(movedWords('down')).toBe('↓ moved down');
    });

    it('O11_AC1 a priority change says its direction; rows that come or go are not moves', () => {
        const marks = movedMarks([p('a', 'normal'), p('b', 'low')], [p('b', 'urgent'), p('a', 'normal'), p('n')]);
        expect(marks).toEqual(new Map([['b', 'up']]));
        expect(movedMarks([p('a'), p('b')], [p('b')])).toEqual(new Map());
    });

    it('many reorders at once are read as the final order, each moved row marked once', () => {
        const before = ['a', 'b', 'c', 'd', 'e'].map((id) => p(id));
        const marks = movedMarks(
            before,
            ['e', 'a', 'b', 'c', 'd'].map((id) => p(id)),
        );
        expect(marks).toEqual(new Map([['e', 'up']]));
    });
});
