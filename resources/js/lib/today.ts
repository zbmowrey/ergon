// The Today page's shape and words (07#3.8, ERG-1628).
import { ago } from './task-query';

/** A task as every section names it. */
export interface TodayTask {
    key: string;
    title: string;
    status: string;
    priority: string;
    project: string | null;
    lane: string | null;
}

/** A finished task: when it closed, how many attempts it took and the result that stands. */
export interface DoneRow extends TodayTask {
    closed_at: string;
    attempts: number;
    result: {
        outcome: string | null;
        summary: string | null;
        holder: string;
        worker_label: string | null;
        model: string | null;
    } | null;
}

/** An open attempt on a task, with the lease state the server read. */
export interface ActiveRow extends TodayTask {
    holder: string;
    worker_label: string | null;
    model: string | null;
    state: string;
    lease_state: string;
    number: number;
    claimed_at: string;
    last_heartbeat_at: string | null;
    progress_note: string | null;
}

/** A task that does not move: why, since when and its open questions. */
export interface WaitingRow extends TodayTask {
    reason: string | null;
    note: string | null;
    blocked_on: string | null;
    questions: string[];
    since: string;
}

export interface NextRow extends TodayTask {
    ready_at: string | null;
}

/** One list: its rows, how many there are (more: at least that many), or why it could not be read. */
export interface TodaySection<T> {
    items: T[];
    total: number;
    more: boolean;
    problem: string;
}

/** A run as its scheduler last reported it. It is not a task and holds no claim. */
export interface RunRow {
    id: string;
    job: string;
    title: string | null;
    model: string | null;
    state: string;
    outcome: string | null;
    started_at: string;
    ended_at: string | null;
    /** By Ergon's clock. */
    last_reported_at: string;
}

export interface TodayRunsData {
    /** The runs open now; null on a past day. */
    open: TodaySection<RunRow> | null;
    ended: TodaySection<RunRow>;
    /** How many ended in the day, by end, the ones not listed too. */
    ended_states: Record<string, number>;
    last_report_at: string | null;
}

export interface TodayPage {
    day: { date: string; zone: string; is_today: boolean; previous: string; next: string };
    as_of: string;
    done: TodaySection<DoneRow>;
    dropped: number;
    /** How things stand now; null on a past day. */
    active: TodaySection<ActiveRow> | null;
    waiting: TodaySection<WaitingRow> | null;
    /** Tasks with an open question that wait for nothing. */
    asked: TodaySection<WaitingRow> | null;
    next: TodaySection<NextRow> | null;
    /** Scheduled runs: beside the tasks, never counted with them. */
    runs: TodayRunsData;
    problem: string;
}

/** A section's total in words: "unavailable" when it could not be read, never 0. */
export function totalWords(s: TodaySection<unknown>): string {
    if (s.problem) return 'unavailable';
    return s.more ? `${s.total}+` : String(s.total);
}

/** How many open attempts have a live lease: a late or expired one is not counted as working. */
export function workingWords(s: TodaySection<ActiveRow>): string {
    if (s.problem) return 'unavailable';
    return s.items.filter((a) => a.lease_state === 'live').length + (s.more ? '+' : '');
}

/** Who worked on it: the holder, its tab and its model, saying so when no model was recorded. */
export function workerWords(w: { holder: string; worker_label: string | null; model: string | null }): string {
    return [w.holder, w.worker_label, w.model ?? 'model not recorded'].filter(Boolean).join(' · ');
}

/** Why a task waits, in words, from its status and what it says it waits for. */
export function waitWords(w: WaitingRow): string {
    const asked = w.questions.length > 0 ? `open question ${w.questions.join(', ')}` : '';
    const why = {
        needs_owner: w.reason === 'approval' ? 'needs your approval' : 'needs you',
        in_review: 'waits for your review',
        blocked: w.blocked_on ? `waits for ${w.blocked_on}` : '',
    }[w.status];
    return [why, asked].filter(Boolean).join(' · ');
}

/** A clock time in the page's zone: "14:05". */
export function clockIn(iso: string, zone: string): string {
    return new Date(iso).toLocaleTimeString('en-GB', { timeZone: zone, hour: '2-digit', minute: '2-digit' });
}

/** The day in words: "Tuesday, December 22, 2026". */
export function dayWords(date: string): string {
    return new Date(date + 'T12:00:00Z').toLocaleDateString('en-US', { timeZone: 'UTC', dateStyle: 'full' });
}

/** A span since a time, in words that do not claim more than a minute's precision. */
export function forWords(iso: string, now: Date): string {
    return ago(iso, now) === '0 min' ? 'under a minute' : ago(iso, now);
}

/** The page's address for a day and zone; an empty value is left out, so no date stays "today". */
export function todayHref(date: string, zone: string): string {
    const params = new URLSearchParams();
    if (date) params.set('date', date);
    if (zone) params.set('zone', zone);
    const s = params.toString();
    return s ? `/today?${s}` : '/today';
}
