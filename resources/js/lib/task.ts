import type { Questions } from './questions';

/** The task page's props (handlers/taskpage): one task, its relations, timeline, attachments and brief. */

export type TaskFields = Record<string, unknown> & {
    key: string;
    title: string;
    status: string;
};

export interface Related {
    key: string;
    title: string;
    status: string;
}

export interface LinkRow {
    id: string;
    kind: string;
    inbound: boolean;
    note: string | null;
    other: Related;
}

export interface Relations {
    parents: Related[];
    children: Related[];
    links: LinkRow[];
}

export interface Change {
    field: string;
    before: unknown;
    after: unknown;
}

export interface Entry {
    kind: 'comment' | 'event';
    id?: string;
    version?: number;
    mine?: boolean;
    edited_at?: string;
    at: string;
    who: string;
    comment_kind?: string;
    body?: string;
    action?: string;
    surface?: string;
    break_glass?: boolean;
    changes?: Change[];
    reason?: string | null;
    from_status?: string | null;
    to_status?: string | null;
}

export interface Timeline {
    entries: Entry[];
    more: boolean;
}

export interface Attachment {
    id: string;
    kind: string;
    role: string;
    title: string | null;
    url: string | null;
    path: string | null;
    file_name: string | null;
    media_type: string | null;
    size_bytes: number | null;
    /** The address of a stored file's bytes; null when Ergon holds none. */
    href: string | null;
    /** The browser shows the file in place; any other is saved. */
    opens: boolean;
    added_by: string;
    created_at: string;
}

export interface TaskPageProps {
    /** The key in the address. */
    requested: string;
    tab: 'task' | 'brief';
    task: TaskFields | null;
    missing: { closest: string[] } | null;
    problems: string[];
    relations?: Relations;
    timeline?: Timeline;
    attachments?: Attachment[];
    /** The task's attempts, newest first (W5-08, attempt.list). */
    attempts?: Attempt[];
    brief?: string;
    /** The status operations the server offers for the task's status (W5-05). */
    menu?: string[];
    /** The fields the page edits (W5-07) and the link kinds it offers. */
    editable?: Editable[];
    link_kinds?: string[];
    /** The instance's time zone, in which the page shows and takes times. */
    zone?: string;
    /** The task's questions, open, answered and withdrawn, and whether it waits in review (W5-09). */
    questions?: Questions;
    review?: boolean;
}

/** A file an attempt changed, as its result reports it. */
export interface Changed {
    repo?: string | null;
    path: string;
    note?: string | null;
}

/** A commit an attempt reports. */
export interface Commit {
    repo?: string | null;
    sha: string;
    url?: string | null;
    title?: string | null;
}

/** One attempt as attempt.list shows it (05#6 AttemptView), with its result once finished and
 * the contract it was told. */
export interface Attempt {
    id: string;
    number: number;
    state: string;
    outcome: string | null;
    holder: string;
    claimed_by: string;
    lane: string;
    worker_label: string | null;
    model: string | null;
    agent_kind: string | null;
    claimed_at: string;
    started_at: string | null;
    lease_expires_at: string | null;
    lease_state: string;
    last_heartbeat_at: string | null;
    heartbeat_count: number;
    progress_note: string | null;
    progress_at: string | null;
    nudge_count: number;
    ended_at: string | null;
    ended_by: string | null;
    end_note: string | null;
    summary?: string | null;
    changed?: Changed[] | null;
    commits?: Commit[] | null;
    verified?: string | null;
    findings?: string[] | null;
    next?: string | null;
    contract_snapshot?: unknown;
}

/** A field the page edits: a choice is one of its options, or none when it is optional. */
export interface Editable {
    name: string;
    kind: 'text' | 'markdown' | 'choice' | 'number' | 'time';
    options?: string[];
    optional?: boolean;
}

/** The work contract's fields, in 02#4.7's order, with their labels. */
export const CONTRACT: [string, string][] = [
    ['goal', 'Goal'],
    ['scope', 'Scope'],
    ['allowed_changes', 'Allowed changes'],
    ['verification', 'Verification'],
    ['prohibited', 'Prohibited'],
    ['data_handling', 'Data handling'],
    ['known_context', 'Known context'],
    ['deliverable', 'Deliverable'],
    ['escalation', 'Escalation'],
];

/** The facts section's fields (07#5 item 4), with their labels. */
export const FACTS: [string, string][] = [
    ['type', 'Type'],
    ['project', 'Project'],
    ['repo', 'Repo'],
    ['area', 'Area'],
    ['tags', 'Tags'],
    ['priority', 'Priority'],
    ['lane', 'Lane'],
    ['reasoning_effort', 'Reasoning effort'],
    ['agent_kind', 'Agent kind'],
    ['effort', 'Effort'],
    ['impact', 'Impact'],
    ['confidence', 'Confidence'],
    ['risk', 'Risk'],
    ['expected_minutes', 'Expected minutes'],
    ['source_kind', 'Source'],
    ['source_url', 'Source address'],
    ['external_ref', 'External ref'],
    ['due_at', 'Due'],
    ['not_before', 'Not before'],
    ['created_at', 'Created'],
    ['ready_at', 'Ready'],
    ['first_started_at', 'First started'],
    ['closed_at', 'Closed'],
    ['resolution', 'Resolution'],
    ['version', 'Version'],
];

/** Whether a field has a value worth showing: not null, not an empty text, list or object. */
export function present(v: unknown): boolean {
    if (v === null || v === undefined || v === '') return false;
    if (Array.isArray(v)) return v.length > 0;
    if (typeof v === 'object') return Object.keys(v).length > 0;
    return true;
}

/** A value in words: lists joined, objects as JSON. */
export function words(v: unknown): string {
    if (Array.isArray(v)) return v.join(', ');
    if (typeof v === 'object' && v !== null) return JSON.stringify(v);
    if (typeof v === 'boolean') return v ? 'yes' : 'no';
    return String(v);
}

/** A stored time as a date and time input takes it, in a zone: 2026-03-31T17:00, with the seconds
 * only when they are not zero. */
export function localTime(iso: string, zone: string): string {
    const at = new Date(iso);
    if (Number.isNaN(at.getTime())) return iso;
    const local = at.toLocaleString('sv-SE', { timeZone: zone, dateStyle: 'short', timeStyle: 'medium' });
    return local
        .padStart(19, '0')
        .replace(' ', 'T')
        .replace(/(T..:..):00$/, '$1');
}

/** An input's local time for reading: 2026-03-31 17:00 (Europe/Paris). */
export function timeWords(local: string, zone: string): string {
    return local === '' ? '' : local.replace('T', ' ') + ' (' + zone + ')';
}

/** A task field's value in words, a time in the zone. */
export function fieldWords(name: string, v: unknown, zone: string): string {
    const time = name === 'not_before' || name.endsWith('_at');
    return time && typeof v === 'string' ? timeWords(localTime(v, zone), zone) : words(v);
}

/** A change's value in short words: null as "none", long text cut to 120 characters. */
export function changeWords(v: unknown): string {
    if (v === null || v === undefined) return 'none';
    const s = words(v);
    return s.length > 120 ? s.slice(0, 117) + '…' : s;
}

/** A file's size in words. */
export function size(bytes: number | null): string {
    if (bytes === null) return '';
    if (bytes < 1000) return bytes + ' B';
    if (bytes < 1_000_000) return (bytes / 1000).toFixed(1) + ' kB';
    return (bytes / 1_000_000).toFixed(1) + ' MB';
}
