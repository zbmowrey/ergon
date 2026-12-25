import { useMemo } from 'react';

import type { Flag } from '../lib/flags';
import { useFresh } from '../lib/fresh';
import { movedWords, useMoved } from '../lib/moved';
import { ago } from '../lib/task-query';
import FlagMarks from './FlagMarks';
import { HoldMark, PriorityMark, StatusMark } from './Marks';

/** A task as the List shows it: task.list's summary view (04#7.3). */
export interface TaskRow {
    id: string;
    key: string;
    title: string;
    status: string;
    status_reason?: string | null;
    priority: string;
    lane?: string | null;
    project?: string | null;
    tags?: string[] | null;
    status_changed_at: string;
    /** Who holds the task's open attempt and its lease state (W5-08); absent when none is open. */
    holder?: string | null;
    lease_state?: string | null;
    last_heartbeat_at?: string | null;
    /** Stuck and slow flags with their sentences, and the task's attention (W6-01). */
    flags?: Flag[] | null;
    attention?: string | null;
    version?: number;
    /** What a worker would follow, on an approval that needs a passkey: the filled fields by name. */
    brief?: Record<string, string>;
}

/** What a reader would notice changing in a row or card; a live refresh that changes it marks it briefly. */
export function rowSignature(t: TaskRow): string {
    return [t.title, t.status, t.status_reason, t.priority, t.lane, t.holder, t.lease_state, t.attention].join('|');
}

/** A row's or card's moved up or down marker, for a minute after a reorder (O-11 criterion 1). */
export function Moved({ dir }: { dir?: 'up' | 'down' }) {
    return dir ? (
        <span className="moved" data-testid="moved">
            {movedWords(dir)}
        </span>
    ) : null;
}

interface Props {
    rows: TaskRow[];
    /** The sentence shown instead of rows when the address could not be read. */
    problem?: string;
    /** True when the address holds any filter or search (the empty state differs). */
    filtered: boolean;
    now: Date;
}

/** The List's rows (07#3.1): key, title, status (with its reason), priority, lane, project, tags,
 * holder and lease state, time in status. */
export default function TaskTable({ rows, problem, filtered, now }: Props) {
    // What a reader would notice changing in a row; a live refresh that changes it marks the row briefly.
    const signatures = useMemo(() => new Map(rows.map((t) => [t.id, rowSignature(t)])), [rows]);
    const fresh = useFresh(signatures);
    const moved = useMoved(rows);
    if (problem) {
        return (
            <p
                role="alert"
                data-testid="problem"
                className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
            >
                ⚠ {problem}
            </p>
        );
    }
    if (rows.length === 0) {
        return (
            <p data-testid="empty" className="panel empty">
                {filtered
                    ? 'No tasks match these filters.'
                    : 'No tasks yet. Producers file tasks through the API or MCP.'}
            </p>
        );
    }
    return (
        <div className="panel overflow-x-auto">
            <table className="rows">
                <thead>
                    <tr>
                        <th scope="col">Key</th>
                        <th scope="col">Title</th>
                        <th scope="col">Status</th>
                        <th scope="col">Priority</th>
                        <th scope="col">Lane</th>
                        <th scope="col">Project</th>
                        <th scope="col">Tags</th>
                        <th scope="col">Holder</th>
                        <th scope="col">In status</th>
                    </tr>
                </thead>
                <tbody>
                    {rows.map((t) => {
                        const tags = t.tags ?? [];
                        return (
                            <tr key={t.id} data-testid="task-row" className={fresh.has(t.id) ? 'flash' : undefined}>
                                <td>
                                    <a href={`/t/${t.key}`} className="link key inline-block leading-6">
                                        {t.key}
                                    </a>
                                    <Moved dir={moved.get(t.id)} />
                                </td>
                                <td className="font-medium">{t.title}</td>
                                <td>
                                    <StatusMark status={t.status} reason={t.status_reason} />{' '}
                                    <FlagMarks flags={t.flags} />
                                </td>
                                <td>
                                    <PriorityMark priority={t.priority} />
                                </td>
                                <td>{t.lane ?? ''}</td>
                                <td>{t.project ?? ''}</td>
                                <td className="text-ink2">
                                    {tags.slice(0, 3).join(', ')}
                                    {tags.length > 3 ? ` +${tags.length - 3}` : ''}
                                </td>
                                <td className="whitespace-nowrap" data-testid="holder">
                                    <HoldMark holder={t.holder} state={t.lease_state} />
                                </td>
                                <td className="whitespace-nowrap text-ink2 tabular-nums">
                                    {ago(t.status_changed_at, now)}
                                </td>
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </div>
    );
}
