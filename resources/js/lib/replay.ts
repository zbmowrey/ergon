// Replay on reconnect (07#6 LV-5, W5-13). The view was read at a seq (the frame's seq prop); when
// the socket comes back the page asks the server how many events came after it.

/** What GET /frame/since answers. */
export interface Gap {
    events: number;
    high: number;
    reload: boolean;
}

/** What the page does after a reconnect: nothing missed, refetch the view, or reload the whole page
 * (a gap over 500 events, or an answer it could not read). */
export function replayAction(gap: Gap | null): 'none' | 'refetch' | 'reload' {
    if (gap === null || gap.reload) return 'reload';
    return gap.events > 0 ? 'refetch' : 'none';
}

/** Asks the server what happened after seq; null when it could not be read. */
export async function readGap(seq: number, get: typeof fetch = fetch): Promise<Gap | null> {
    try {
        const res = await get('/frame/since?seq=' + seq, {
            headers: { Accept: 'application/json' },
            credentials: 'same-origin',
        });
        return res.ok ? ((await res.json()) as Gap) : null;
    } catch {
        return null;
    }
}
