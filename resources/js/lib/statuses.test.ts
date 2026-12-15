import { describe, expect, it } from 'vite-plus/test';

import { liveWord, openCount, statusLabel } from './statuses';

describe('statusLabel', () => {
    it('names each status in words and leaves an unknown one as it is', () => {
        expect(statusLabel('in_progress')).toBe('In progress');
        expect(statusLabel('needs_owner')).toBe('Needs owner');
        expect(statusLabel('later')).toBe('later');
    });
});

describe('openCount', () => {
    it('adds every open status and leaves done and dropped out', () => {
        expect(openCount({ inbox: 2, ready: 1, blocked: 3, done: 40, dropped: 5 })).toBe(6);
        expect(openCount({})).toBe(0);
    });
});

describe('liveWord', () => {
    it('S16_AC2 says Live when connected, Reconnecting meanwhile, and Not live once too long', () => {
        expect(liveWord('connected', false)).toBe('Live');
        expect(liveWord('reconnecting', false)).toBe('Reconnecting');
        expect(liveWord('connecting', false)).toBe('Reconnecting');
        expect(liveWord('failed', true)).toBe('Not live: reload to refresh');
    });
});
