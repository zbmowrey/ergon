import { describe, expect, it } from 'vite-plus/test';

import { rowSignature } from '../components/TaskTable';
import { REFETCH_EVERY_MS } from './settle';
import { type Flag, levelMark, marked, stuckWords } from './flags';

const flag = (level: string, code = 'x'): Flag => ({ code, level, since: '2026-12-15T11:00:00Z', message: code });

describe('flags', () => {
    it('S17_AC1 a marker that depends on time alone shows within the 30 s refresh', () => {
        expect(REFETCH_EVERY_MS).toBeLessThanOrEqual(30_000);
    });

    it('O08_AC5 a row whose attention clears reads as changed, so the marker goes with the next read', () => {
        const base = {
            id: 'a',
            key: 'E-1',
            title: 't',
            status: 'in_progress',
            priority: 'normal',
            status_changed_at: '',
        };
        expect(rowSignature({ ...base, attention: 'stuck' })).not.toBe(rowSignature({ ...base, attention: 'none' }));
    });

    it('O08_AC6 marks a level with a shape and a word, not colour alone', () => {
        expect(levelMark('stuck')).toEqual({ glyph: '▲', word: 'Stuck' });
        expect(levelMark('slow')).toEqual({ glyph: '◆', word: 'Slow' });
    });

    it('lists stuck flags before slow ones and drops any other level', () => {
        const out = marked([flag('slow', 'a'), flag('info', 'b'), flag('stuck', 'c')]);
        expect(out.map((f) => f.code)).toEqual(['c', 'a']);
        expect(marked(undefined)).toEqual([]);
    });

    it('reads the most one read counts as 200+', () => {
        expect(stuckWords(3)).toBe('3');
        expect(stuckWords(200)).toBe('200+');
    });
});
