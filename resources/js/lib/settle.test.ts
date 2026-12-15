import { describe, expect, it } from 'vite-plus/test';

import { Settler, type Timers } from './settle';

/** A clock the test moves by hand. */
function fakeTimers() {
    let now = 0;
    let next = 1;
    const due = new Map<number, { at: number; fn: () => void }>();
    const timers: Timers = {
        set: (fn, ms) => {
            due.set(next, { at: now + ms, fn });
            return next++;
        },
        clear: (id) => void due.delete(id),
        now: () => now,
    };
    const advance = (ms: number) => {
        const until = now + ms;
        for (;;) {
            const ready = [...due.entries()].filter(([, t]) => t.at <= until).sort((a, b) => a[1].at - b[1].at);
            if (ready.length === 0) {
                break;
            }
            const [id, t] = ready[0];
            due.delete(id);
            now = t.at;
            t.fn();
        }
        now = until;
    };
    return { timers, advance };
}

describe('Settler', () => {
    it('O11_AC3 runs once, 500 ms after the last of a burst of signals (LV-3)', () => {
        const { timers, advance } = fakeTimers();
        let runs = 0;
        const s = new Settler(() => runs++, timers);
        s.signal();
        advance(200);
        s.signal();
        advance(200);
        s.signal();
        advance(499);
        expect(runs).toBe(0);
        advance(1);
        expect(runs).toBe(1);
        advance(5000);
        expect(runs).toBe(1);
    });

    it('O06_AC1 still runs within 1.5 s when signals never stop (O-06 criterion 1)', () => {
        const { timers, advance } = fakeTimers();
        let runs = 0;
        const s = new Settler(() => runs++, timers);
        for (let i = 0; i < 10; i++) {
            s.signal();
            advance(300);
        }
        expect(runs).toBe(2);
    });

    it('runs nothing with no signal, and nothing once cancelled', () => {
        const { timers, advance } = fakeTimers();
        let runs = 0;
        const s = new Settler(() => runs++, timers);
        advance(10_000);
        s.signal();
        s.cancel();
        advance(10_000);
        expect(runs).toBe(0);
    });
});
