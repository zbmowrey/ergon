import { useEffect, useRef, useState } from 'react';

/** How long a row or card shows that it moved up or down (O-11 criterion 1, provisional). */
export const MOVED_MS = 60_000;

const RANK: Record<string, number> = { urgent: 0, high: 1, normal: 2, low: 3 };

/** A row's place in the order: its id and its priority. */
export interface Placed {
    id: string;
    priority: string;
}

/** The ids, of those in both orders, that keep their relative order: a longest increasing run of
 * their old places, read in the new order. Whatever is not in it moved. */
function stayed(oldIndex: ReadonlyMap<string, number>, common: string[]): Set<string> {
    const tails: number[] = [];
    const tailIds: string[][] = [];
    for (const id of common) {
        const v = oldIndex.get(id) ?? 0;
        let lo = 0;
        let hi = tails.length;
        while (lo < hi) {
            const mid = (lo + hi) >> 1;
            if ((tails[mid] ?? 0) < v) lo = mid + 1;
            else hi = mid;
        }
        tails[lo] = v;
        tailIds[lo] = [...(lo > 0 ? (tailIds[lo - 1] ?? []) : []), id];
    }
    return new Set(tailIds[tails.length - 1] ?? []);
}

/**
 * Which rows moved up or down between two reads of one ordered view (O-11 criterion 1). A priority
 * change says the direction itself; otherwise the fewest rows whose moves explain the new order are
 * marked, by where they now sit among the rows both reads hold. Rows that came or went are not moves.
 */
export function movedMarks(before: Placed[], after: Placed[]): Map<string, 'up' | 'down'> {
    const out = new Map<string, 'up' | 'down'>();
    const was = new Map(before.map((r) => [r.id, r]));
    const common = after.filter((r) => was.has(r.id));
    const oldCommon = before.filter((r) => common.some((c) => c.id === r.id)).map((r) => r.id);
    const oldIndex = new Map(oldCommon.map((id, i) => [id, i]));
    const keep = stayed(
        oldIndex,
        common.map((r) => r.id),
    );
    common.forEach((r, i) => {
        const old = was.get(r.id);
        const pr = (RANK[r.priority] ?? 9) - (RANK[old?.priority ?? ''] ?? 9);
        if (old && pr !== 0) {
            out.set(r.id, pr < 0 ? 'up' : 'down');
        } else if (!keep.has(r.id)) {
            out.set(r.id, i < (oldIndex.get(r.id) ?? i) ? 'up' : 'down');
        }
    });
    return out;
}

/** The marks of the last minute's moves, each kept for MOVED_MS from the read that showed it. */
export function useMoved(rows: Placed[]): ReadonlyMap<string, 'up' | 'down'> {
    const seen = useRef<Placed[] | null>(null);
    const [marks, setMarks] = useState<ReadonlyMap<string, 'up' | 'down'>>(new Map());
    // Each move's timer outlives later reads, so a mark lasts its minute; all stop when the view goes.
    const timers = useRef<number[]>([]);
    useEffect(() => () => timers.current.forEach((t) => window.clearTimeout(t)), []);
    useEffect(() => {
        const before = seen.current;
        seen.current = rows;
        if (before === null) return;
        const moved = movedMarks(before, rows);
        if (moved.size === 0) return;
        setMarks((m) => new Map([...m, ...moved]));
        const timer: number = window.setTimeout(
            () =>
                setMarks((m) => {
                    const next = new Map(m);
                    for (const id of moved.keys()) next.delete(id);
                    return next;
                }),
            MOVED_MS,
        );
        timers.current.push(timer);
    }, [rows]);
    return marks;
}

/** A moved row's marker in words and an arrow, not colour alone. */
export function movedWords(dir: 'up' | 'down'): string {
    return dir === 'up' ? '↑ moved up' : '↓ moved down';
}
