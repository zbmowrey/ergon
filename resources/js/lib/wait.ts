import { useEffect, useState } from 'react';

/** The wait in whole seconds that a refused sign-in flashed to the page, or 0 when it flashed none. */
export function flashedWait(flash: Record<string, unknown>): number {
    const wait = flash.wait;
    return typeof wait === 'number' && Number.isFinite(wait) && wait > 0 ? Math.ceil(wait) : 0;
}

/** The whole seconds from now until endsAt (both in milliseconds), never less than 0. */
export function secondsLeft(endsAt: number, now: number): number {
    return Math.max(0, Math.ceil((endsAt - now) / 1000));
}

/**
 * Counts down the wait the page was flashed, second by second, to 0. Every answer from the server
 * brings a new flash object, so a new refusal starts the count again and any other answer ends it.
 * The count is measured against the clock, so a tab the browser slowed still ends on time.
 */
export function useWait(flash: Record<string, unknown>): number {
    const [left, setLeft] = useState(() => flashedWait(flash));

    useEffect(() => {
        const wait = flashedWait(flash);
        setLeft(wait);
        if (wait === 0) {
            return;
        }
        const endsAt = Date.now() + wait * 1000;
        const timer = setInterval(() => {
            const now = secondsLeft(endsAt, Date.now());
            setLeft(now);
            if (now === 0) {
                clearInterval(timer);
            }
        }, 250);
        return () => clearInterval(timer);
    }, [flash]);

    return left;
}
