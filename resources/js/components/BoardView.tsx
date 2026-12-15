import { type BoardColumn, swimlanes } from '../lib/board';
import { holdWords } from '../lib/lease';
import { type Counts, STATUSES, statusLabel } from '../lib/statuses';
import { ago } from '../lib/task-query';

interface Props {
    columns: BoardColumn[];
    counts: Counts;
    lanes: string[];
    by: 'none' | 'lane';
    closedWindowDays: number;
    problem?: string;
    now: Date;
}

/** The Board (07#3.2): a column per status headed by the server's count, optionally one row per lane. */
export default function BoardView({ columns, counts, lanes, by, closedWindowDays, problem, now }: Props) {
    if (problem) {
        return (
            <p role="alert" data-testid="problem" className="text-sm">
                ⚠ {problem}
            </p>
        );
    }
    const rows = swimlanes(columns, lanes, by);
    return (
        <div className="space-y-6">
            {rows.map((row) => (
                <section key={row.key} aria-label={row.name || 'Board'} data-testid="swimlane">
                    {row.name && <h2 className="mb-2 font-semibold">{row.name}</h2>}
                    <div className="flex gap-3 overflow-x-auto">
                        {row.columns.map((col) => {
                            const closed = col.status === 'done' || col.status === 'dropped';
                            return (
                                <div
                                    key={col.status}
                                    data-testid="column"
                                    data-status={col.status}
                                    className="w-56 shrink-0"
                                >
                                    <h3 className="mb-1 text-sm font-semibold">
                                        {statusLabel(col.status)}{' '}
                                        <span data-testid="column-count">
                                            {counts[col.status as keyof Counts] ?? 0}
                                        </span>
                                    </h3>
                                    {closed && (
                                        <p className="text-xs text-gray-500">last {closedWindowDays} days shown</p>
                                    )}
                                    {col.items.length === 0 ? (
                                        <p className="text-sm text-gray-500">none</p>
                                    ) : (
                                        <ul className="max-h-96 space-y-2 overflow-y-auto">
                                            {col.items.map((t) => (
                                                <li
                                                    key={t.id}
                                                    data-testid="card"
                                                    className="rounded border border-gray-200 p-2 text-sm"
                                                >
                                                    <a href={`/t/${t.key}`} className="underline">
                                                        {t.key}
                                                    </a>{' '}
                                                    {t.title}
                                                    <div className="text-xs text-gray-600">
                                                        {t.priority}
                                                        {t.lane ? ` · ${t.lane}` : ''}
                                                        {t.status_reason ? ` · ${t.status_reason}` : ''}
                                                        {' · '}
                                                        {ago(t.status_changed_at, now)}
                                                    </div>
                                                    {t.holder && (
                                                        <div className="text-xs" data-testid="card-holder">
                                                            {holdWords(t.holder, t.lease_state)}
                                                        </div>
                                                    )}
                                                    {(t.tags ?? []).length > 0 && (
                                                        <div className="text-xs text-gray-600">
                                                            {(t.tags ?? []).slice(0, 3).join(', ')}
                                                        </div>
                                                    )}
                                                </li>
                                            ))}
                                        </ul>
                                    )}
                                    {col.more && <p className="mt-1 text-xs text-gray-500">more tasks than shown</p>}
                                </div>
                            );
                        })}
                    </div>
                </section>
            ))}
        </div>
    );
}

export { STATUSES };
