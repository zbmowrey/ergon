import { describe, expect, it } from 'vite-plus/test';

import { at, holdWords, leaseWords } from './lease';

describe('lease words', () => {
    it('names each lease state in words', () => {
        expect(leaseWords('live')).toBe('lease live');
        expect(leaseWords('late')).toBe('heartbeat late');
        expect(leaseWords('expired')).toBe('lease expired');
        expect(leaseWords('stopped')).toBe('lease stopped');
        expect(leaseWords('none')).toBe('no lease');
        expect(leaseWords(null)).toBe('no lease');
        expect(leaseWords('odd')).toBe('odd');
    });
    it('says who holds a task, or nothing', () => {
        expect(holdWords('worker-2', 'late')).toBe('worker-2 · heartbeat late');
        expect(holdWords(null, 'live')).toBe('');
    });
    it('writes a time to the minute', () => {
        expect(at('2026-12-15T14:32:10Z')).toBe('2026-12-15 14:32 UTC');
        expect(at(null)).toBe('');
    });
});
