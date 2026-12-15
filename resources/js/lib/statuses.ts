/** The statuses in the order the frame shows them (02#5), each with the word the page uses. */
export const STATUSES = [
    { status: 'inbox', label: 'Inbox' },
    { status: 'ready', label: 'Ready' },
    { status: 'claimed', label: 'Claimed' },
    { status: 'in_progress', label: 'In progress' },
    { status: 'needs_owner', label: 'Needs owner' },
    { status: 'blocked', label: 'Blocked' },
    { status: 'in_review', label: 'In review' },
    { status: 'done', label: 'Done' },
    { status: 'dropped', label: 'Dropped' },
] as const;

export type Status = (typeof STATUSES)[number]['status'];

/** The number of tasks in each status, as the server counts them (the frame's counts prop). */
export type Counts = Partial<Record<Status, number>>;

const OPEN: readonly Status[] = ['inbox', 'ready', 'claimed', 'in_progress', 'needs_owner', 'blocked', 'in_review'];

/** The word for a status; an unknown one shows as it is. */
export function statusLabel(status: string): string {
    return STATUSES.find((s) => s.status === status)?.label ?? status;
}

/** The number of open tasks: every status but done and dropped. */
export function openCount(counts: Counts): number {
    return OPEN.reduce((n, s) => n + (counts[s] ?? 0), 0);
}

/** The frame's count for Waiting on me (07#3.3): tasks needing the owner and tasks in review. */
export function waitingCount(counts: Counts): number {
    return (counts.needs_owner ?? 0) + (counts.in_review ?? 0);
}

/** What the live indicator says (07#2, 06#6): Live, Reconnecting, or Not live once the socket has been down too long. */
export function liveWord(status: string, notLive: boolean): string {
    if (notLive) {
        return 'Not live: reload to refresh';
    }
    return status === 'connected' ? 'Live' : 'Reconnecting';
}
