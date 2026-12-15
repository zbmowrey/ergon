import { describe, expect, it } from 'vite-plus/test';

import { isLong, statusStays, textChange } from './history';
import type { Entry } from './task';

const ev = (at: string, from?: string, to?: string): Entry => ({
    kind: 'event',
    at,
    who: 'claude',
    action: 'task.move',
    from_status: from ?? null,
    to_status: to ?? null,
});

describe('statusStays', () => {
    it('O04_AC2 a status change shows how long the task spent in the status it left', () => {
        const entries = [
            ev('2026-12-15T12:00:00Z', 'in_progress', 'in_review'),
            ev('2026-12-15T09:30:00Z', 'ready', 'in_progress'),
            ev('2026-12-15T09:00:00Z', 'inbox', 'ready'),
        ];
        const stays = statusStays(entries, '2026-12-14T09:00:00Z', true);
        expect(stays.get(0)).toBe('2 h');
        expect(stays.get(1)).toBe('30 min');
        expect(stays.get(2)).toBe('24 h');
    });

    it('O04_AC2 leaves a stay out when its start is not in the history shown', () => {
        const entries = [ev('2026-12-15T12:00:00Z', 'ready', 'in_progress')];
        expect(statusStays(entries, '2026-12-14T09:00:00Z', false).size).toBe(0);
        expect(statusStays([ev('2026-12-15T12:00:00Z')], null, true).size).toBe(0);
    });
});

describe('textChange', () => {
    it('O04_AC3 a long field shows what changed in it, not two full copies', () => {
        const base = 'x'.repeat(200);
        const before = base + ' the old words ' + base;
        const after = base + ' the new words ' + base;
        expect(isLong(before)).toBe(true);
        expect(isLong('short')).toBe(false);
        expect(isLong('two\nlines')).toBe(true);
        const d = textChange(before, after);
        expect(d.removed).toBe('old');
        expect(d.added).toBe('new');
        expect(d.lead.startsWith('…')).toBe(true);
        expect(d.tail.endsWith('…')).toBe(true);
        expect((d.lead + d.removed + d.added + d.tail).length).toBeLessThan(80);
    });

    it('an addition or a removal alone has one side empty', () => {
        expect(textChange('abc', 'abXc')).toEqual({ lead: 'ab', removed: '', added: 'X', tail: 'c' });
        expect(textChange('abXc', 'abc')).toEqual({ lead: 'ab', removed: 'X', added: '', tail: 'c' });
    });
});
