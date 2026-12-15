import type { Entry } from './task';
import { ago } from './task-query';

/**
 * How long the task spent in the status each status change left (O-04 criterion 2), by entry index.
 * Entries are newest first; the stay began at the next older entry that entered that status, or at
 * the task's creation when no older status change exists and the whole history is shown. A stay
 * whose start is not in the shown history is left out rather than guessed.
 */
export function statusStays(entries: Entry[], createdAt: string | null, complete: boolean): Map<number, string> {
    const out = new Map<number, string>();
    entries.forEach((e, i) => {
        if (!e.from_status || !e.to_status) return;
        const older = entries.slice(i + 1);
        const entered = older.find((o) => o.to_status === e.from_status && o.from_status);
        const anyOlder = older.some((o) => o.from_status && o.to_status);
        const start = entered?.at ?? (!anyOlder && complete ? createdAt : null);
        if (start) out.set(i, ago(start, new Date(e.at)));
    });
    return out;
}

/** Text longer than this, or on several lines, is shown as what changed in it, not as two copies. */
export const LONG = 120;
const CONTEXT = 30;

/** What changed in a long text (O-04 criterion 3): the part removed and the part added, with a
 * little of the unchanged text on each side. */
export interface TextChange {
    lead: string;
    removed: string;
    added: string;
    tail: string;
}

export function isLong(v: unknown): v is string {
    return typeof v === 'string' && (v.length > LONG || v.includes('\n'));
}

export function textChange(before: string, after: string): TextChange {
    let p = 0;
    while (p < before.length && p < after.length && before[p] === after[p]) p++;
    let s = 0;
    while (
        s < before.length - p &&
        s < after.length - p &&
        before[before.length - 1 - s] === after[after.length - 1 - s]
    )
        s++;
    const lead = before.slice(Math.max(0, p - CONTEXT), p);
    const tail = before.slice(before.length - s, before.length - s + CONTEXT);
    return {
        lead: (p > CONTEXT ? '…' : '') + lead,
        removed: before.slice(p, before.length - s),
        added: after.slice(p, after.length - s),
        tail: tail + (s > CONTEXT ? '…' : ''),
    };
}
