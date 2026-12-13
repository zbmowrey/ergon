import { describe, expect, it } from 'vite-plus/test';

import { flashedWait, secondsLeft } from './wait';

describe('flashedWait', () => {
    it('reads the seconds a refusal flashed, rounded up', () => {
        expect(flashedWait({ wait: 42 })).toBe(42);
        expect(flashedWait({ wait: 0.2 })).toBe(1);
    });

    it('is 0 with no wait, or one that is not a positive number', () => {
        expect(flashedWait({})).toBe(0);
        expect(flashedWait({ wait: '42' })).toBe(0);
        expect(flashedWait({ wait: -3 })).toBe(0);
        expect(flashedWait({ wait: Number.NaN })).toBe(0);
        expect(flashedWait({ wait: Number.POSITIVE_INFINITY })).toBe(0);
    });
});

describe('secondsLeft', () => {
    it('rounds the time left up to whole seconds', () => {
        expect(secondsLeft(60_000, 0)).toBe(60);
        expect(secondsLeft(60_000, 59_001)).toBe(1);
        expect(secondsLeft(60_000, 18_500)).toBe(42);
    });

    it('is 0 at the end and after it', () => {
        expect(secondsLeft(60_000, 60_000)).toBe(0);
        expect(secondsLeft(60_000, 75_000)).toBe(0);
    });
});
