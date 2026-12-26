import { BACKGROUND } from './background';

// Replay on reconnect (07#6 LV-5, W5-13). The view was read at a seq (the frame's seq prop); when
// the socket comes back the page asks the server how many events came after it.

/** What GET /frame/since answers. */
export interface Gap {
    events: number;
    high: number;
    reload: boolean;
}

/** What the page does after a reconnect: nothing missed, refetch the view, reload the whole page
 * (a gap over 500 events), or say it is behind when the answer could not be read (S-15 criterion 3:
 * the page says it is not current and offers the reload, instead of a reload that may fail too). */
export function replayAction(gap: Gap | null): 'none' | 'refetch' | 'reload' | 'behind' {
    if (gap === null) return 'behind';
    if (gap.reload) return 'reload';
    return gap.events > 0 ? 'refetch' : 'none';
}

/** Asks the server what happened after seq; null when it could not be read. */
export async function readGap(seq: number, get: typeof fetch = fetch): Promise<Gap | null> {
    try {
        const res = await get('/frame/since?seq=' + seq, {
            headers: { Accept: 'application/json', ...BACKGROUND },
            credentials: 'same-origin',
        });
        return res.ok ? ((await res.json()) as Gap) : null;
    } catch {
        return null;
    }
}
