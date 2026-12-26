import { router } from '@inertiajs/react';
import { afterEach, describe, expect, it, vi } from 'vite-plus/test';

import { followRefusal } from './refusal';

afterEach(() => vi.restoreAllMocks());

/** Follows refusals with the router's events in hand: what is shown, and a way to fire one. */
function follow() {
    const heard = new Map<string, (event: never) => unknown>();
    const off = vi.fn<() => void>();
    vi.spyOn(router, 'on').mockImplementation((name, on) => {
        heard.set(name, on as (event: never) => unknown);
        return off;
    });
    const seen = { shown: '', off, stop: () => {} };
    seen.stop = followRefusal((problem) => (seen.shown = problem));
    const flash = (words: object) => heard.get('flash')?.({ detail: { flash: words } } as never);
    const start = (method: string) => heard.get('start')?.({ detail: { visit: { method } } } as never);
    return { seen, flash, start };
}

describe('followRefusal', () => {
    it('LV-8 keeps the refusal through a live reload, until the person sends a change', () => {
        const { seen, flash, start } = follow();
        flash({ problem: 'ERG-1: no.' });
        start('get');
        expect(seen.shown).toBe('ERG-1: no.');
        start('post');
        expect(seen.shown).toBe('');
    });

    it('shows the newest answer: a later refusal, or none when the change was taken', () => {
        const { seen, flash } = follow();
        flash({ problem: 'first' });
        flash({ problem: 'second' });
        expect(seen.shown).toBe('second');
        flash({ done: 'saved' });
        expect(seen.shown).toBe('');
    });

    it('stops listening when the page goes', () => {
        const { seen } = follow();
        seen.stop();
        expect(seen.off).toHaveBeenCalledTimes(2);
    });
});
