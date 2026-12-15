import { holdWords } from '../lib/lease';
import { statusLabel } from '../lib/statuses';
import { ago } from '../lib/task-query';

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
    if (problem) {
        return (
            <p role="alert" data-testid="problem" className="text-sm">
                ⚠ {problem}
            </p>
        );
    }
    if (rows.length === 0) {
        return (
            <p data-testid="empty" className="text-sm">
                {filtered
                    ? 'No tasks match these filters.'
                    : 'No tasks yet. Producers file tasks through the API or MCP.'}
            </p>
        );
    }
    return (
        <table className="w-full text-left text-sm">
            <thead>
                <tr className="border-b border-gray-200">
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
                        <tr key={t.id} data-testid="task-row" className="border-b border-gray-100">
                            <td className="whitespace-nowrap">
                                <a href={`/t/${t.key}`} className="inline-block leading-6 underline">
                                    {t.key}
                                </a>
                            </td>
                            <td>{t.title}</td>
                            <td className="whitespace-nowrap">
                                {statusLabel(t.status)}
                                {t.status_reason ? ` · ${t.status_reason}` : ''}
                            </td>
                            <td>{t.priority}</td>
                            <td>{t.lane ?? ''}</td>
                            <td>{t.project ?? ''}</td>
                            <td>
                                {tags.slice(0, 3).join(', ')}
                                {tags.length > 3 ? ` +${tags.length - 3}` : ''}
                            </td>
                            <td className="whitespace-nowrap" data-testid="holder">
                                {holdWords(t.holder, t.lease_state)}
                            </td>
                            <td className="whitespace-nowrap">{ago(t.status_changed_at, now)}</td>
                        </tr>
                    );
                })}
            </tbody>
        </table>
    );
}
