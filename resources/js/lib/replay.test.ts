import { describe, expect, it } from 'vite-plus/test';

import { readGap, replayAction } from './replay';

describe('replayAction', () => {
    it('S15_AC1 does nothing when nothing was missed, refetches a small gap, reloads a large one', () => {
        expect(replayAction({ events: 0, high: 9, reload: false })).toBe('none');
        expect(replayAction({ events: 20, high: 29, reload: false })).toBe('refetch');
        expect(replayAction({ events: 501, high: 900, reload: true })).toBe('reload');
    });

    it('S15_AC3 says the page is behind when the catch-up read fails, instead of reloading blind', () => {
        expect(replayAction(null)).toBe('behind');
    });
});

describe('readGap', () => {
    it('S15_AC2 reads the gap after the seq, and null when the server cannot be read', async () => {
        const urls: string[] = [];
        const ok = (async (url: string) => {
            urls.push(url);
            return new Response(JSON.stringify({ events: 3, high: 12, reload: false }));
        }) as typeof fetch;
        expect(await readGap(9, ok)).toEqual({ events: 3, high: 12, reload: false });
        expect(urls).toEqual(['/frame/since?seq=9']);
        const down = (async () => {
            throw new Error('offline');
        }) as typeof fetch;
        expect(await readGap(9, down)).toBeNull();
        const bad = (async () => new Response('no', { status: 500 })) as typeof fetch;
        expect(await readGap(9, bad)).toBeNull();
    });
});
