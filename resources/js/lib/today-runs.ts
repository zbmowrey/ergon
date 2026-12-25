// The words of the scheduled runs on the Today page (07#3.8, 02#22, ERG-1639).
import { forWords, type RunRow, type TodayRunsData } from './today';

/** An open run is reported at least every 15 minutes (08#18 SR-6): two missed reports are silence. */
export const SILENT_MS = 30 * 60_000;

/** The word for each state, in the order the counts show them, with the task status whose mark it borrows. */
const STATES: Record<string, { word: string; mark: string }> = {
    running: { word: 'running', mark: 'in_progress' },
    waiting: { word: 'needs somebody', mark: 'needs_owner' },
    succeeded: { word: 'succeeded', mark: 'done' },
    failed: { word: 'failed', mark: 'blocked' },
    lost: { word: 'lost', mark: 'blocked' },
    cancelled: { word: 'cancelled', mark: 'dropped' },
};

export const runWord = (state: string): string => STATES[state]?.word ?? state;

export const runMark = (state: string): string => STATES[state]?.mark ?? 'inbox';

/** Whether an open run has gone unreported too long at the read, so its state may no longer hold. */
export function isSilent(run: RunRow, asOf: Date): boolean {
    return asOf.getTime() - new Date(run.last_reported_at).getTime() > SILENT_MS;
}

/**
 * The counts in words, each open run counted once. A silent run counts as silent, not as running, but one that
 * waits for somebody stays with the waiting ones, which say how many of them are also silent. An unread list is never 0.
 */
export function runCounts({ open, ended, ended_states }: TodayRunsData, asOf: Date): string {
    const counts: Record<string, number> = {};
    let waitingSilent = 0;
    for (const r of open?.items ?? []) {
        const silent = isSilent(r, asOf);
        const waiting = r.state === 'waiting';
        if (silent && waiting) waitingSilent++;
        const word = silent && !waiting ? 'silent' : runWord(r.state);
        counts[word] = (counts[word] ?? 0) + 1;
    }
    const also = (name: string) =>
        name === runWord('waiting') && waitingSilent ? ` (${waitingSilent} also silent)` : '';
    const words = (names: string[]) => names.filter((n) => counts[n]).map((n) => `${counts[n]} ${n}${also(n)}`);
    const now = open?.problem ? ['open jobs unavailable'] : words(['running', runWord('waiting'), 'silent']);
    if (open?.more) now.push('more open');
    const ends = Object.keys(STATES)
        .filter((s) => ended_states[s])
        .map((s) => `${ended_states[s]} ${runWord(s)}`);
    return [...now, ...(ended.problem ? ['ended jobs unavailable'] : ends)].join(' · ');
}

/** How fresh the feed is at the read. With no open run an old report does not tell an idle scheduler from a dead one. */
export function feedWords({ open, ended, last_report_at }: TodayRunsData, asOf: Date): string {
    if (ended.problem) return 'The time of the last report is unavailable.';
    if (!last_report_at) return 'No scheduler has ever reported to Ergon, so nothing is known of its jobs.';
    const last = `Last report ${forWords(last_report_at, asOf)} ago.`;
    const old = asOf.getTime() - new Date(last_report_at).getTime() > SILENT_MS;
    if (!open || open.problem || !old) return last;
    return open.items.length > 0
        ? `${last} The feed may be disconnected: open jobs should report every 15 minutes.`
        : `${last} With no job open, that does not tell an idle scheduler from a stopped one.`;
}
