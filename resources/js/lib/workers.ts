import { ago } from './task-query';

/** One open attempt of a worker, as the Workers page shows it (07#3.4). */
export interface WorkerAttempt {
    id: string;
    task_key: string;
    task_title: string;
    state: string;
    lease_state: string;
    last_heartbeat_at: string | null;
    progress_note: string | null;
    nudge_count: number;
}

export interface Worker {
    handle: string;
    display_name: string;
    agent_kind: string | null;
    worker_label: string | null;
    last_seen_at: string | null;
    held: { at: string; by: string | null; reason: string | null } | null;
    attempts: WorkerAttempt[];
    group: 'working' | 'stalled' | 'idle' | 'not_seen';
}

export interface LaneRow {
    key: string;
    name: string;
    eligible: number;
    next: { key: string; title: string } | null;
    open: number;
    lease_states: Record<string, number>;
    nobody_pulling: boolean;
}

export interface WorkersPage {
    workers: Worker[];
    lanes: LaneRow[];
    problem: string;
}

/** The sections of the workers table, in order, with what each says. */
export const GROUPS: { id: Worker['group']; title: string; note: string }[] = [
    { id: 'working', title: 'Working', note: 'an open attempt whose lease is live' },
    { id: 'stalled', title: 'Needs a look', note: 'open attempts, none with a live lease' },
    { id: 'idle', title: 'Idle', note: 'finished an attempt within the idle window' },
    { id: 'not_seen', title: 'Not seen recently', note: 'nothing open, nothing finished within the idle window' },
];

/** Workers grouped as the page lists them; an empty group is left out. */
export function grouped(workers: Worker[]): { id: Worker['group']; title: string; note: string; workers: Worker[] }[] {
    return GROUPS.map((g) => ({ ...g, workers: workers.filter((w) => w.group === g.id) })).filter(
        (g) => g.workers.length > 0,
    );
}

/** How many workers are working: only a live lease counts, a late or expired holder does not. */
export function workingCount(workers: Worker[]): number {
    return workers.filter((w) => w.attempts.some((a) => a.lease_state === 'live')).length;
}

/** "3 min ago" or "never", for a heartbeat or a last-seen time. */
export function sinceWords(iso: string | null | undefined, now: Date): string {
    return iso ? `${ago(iso, now)} ago` : 'never';
}

/** A lane's open attempts by lease state, in words: "2 live, 1 late"; "none" with nothing open. */
export function leaseSummary(states: Record<string, number>): string {
    const parts = Object.entries(states)
        .filter(([, n]) => n > 0)
        .map(([s, n]) => `${n} ${s}`);
    return parts.length > 0 ? parts.join(', ') : 'none';
}
