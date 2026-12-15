// The timing of a live view (07#6): signals settle into one refetch (LV-3), and every view
// refetches on a clock while it is shown (LV-4, LV-7).

/** Signals this close together are one refetch (LV-3). */
export const SETTLE_MS = 500;
/** A steady stream of signals still refetches this often, so a change shows within 2 s (O-06 criterion 1). */
export const SETTLE_MAX_MS = 1500;
/** The clock refetch of time-driven flags and counts (LV-4, dashboard.refresh_seconds). */
export const REFETCH_EVERY_MS = 30_000;

/** The clock a Settler runs on; the browser's in the page, a fake one in tests. */
export interface Timers {
    set(fn: () => void, ms: number): number;
    clear(id: number): void;
    now(): number;
}

export const browserTimers: Timers = {
    set: (fn, ms) => window.setTimeout(fn, ms),
    clear: (id) => window.clearTimeout(id),
    now: () => Date.now(),
};

/**
 * Turns a burst of signals into one call: the call runs once no signal has come for settleMs, or
 * maxMs after the burst's first signal, whichever is sooner.
 */
export class Settler {
    private timer: number | null = null;
    private first = 0;

    constructor(
        private readonly run: () => void,
        private readonly timers: Timers,
        private readonly settleMs = SETTLE_MS,
        private readonly maxMs = SETTLE_MAX_MS,
    ) {}

    signal(): void {
        const now = this.timers.now();
        if (this.timer === null) {
            this.first = now;
        } else {
            this.timers.clear(this.timer);
        }
        const wait = Math.max(0, Math.min(this.settleMs, this.first + this.maxMs - now));
        this.timer = this.timers.set(() => {
            this.timer = null;
            this.run();
        }, wait);
    }

    cancel(): void {
        if (this.timer !== null) {
            this.timers.clear(this.timer);
            this.timer = null;
        }
    }
}
