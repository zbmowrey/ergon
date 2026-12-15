import { Link } from '@inertiajs/react';
import { useState } from 'react';

import { leaseWords } from '../lib/lease';
import { grouped, type LaneRow, leaseSummary, sinceWords, type Worker, type WorkersPage } from '../lib/workers';
import { HoldMark } from './Marks';

export type HoldAct = (handle: string, hold: boolean, reason: string) => void;

interface Props {
    page: WorkersPage;
    now: Date;
    onHold: HoldAct;
    busy?: boolean;
}

/** The Workers view (07#3.4, O-18): who holds what and how each lease is doing, then the lanes. */
export default function WorkersView({ page, now, onHold, busy = false }: Props) {
    if (page.problem) {
        return (
            <p
                role="alert"
                data-testid="problem"
                className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
            >
                ⚠ {page.problem}
            </p>
        );
    }
    const groups = grouped(page.workers);
    return (
        <div className="space-y-8">
            <section aria-labelledby="workers-h">
                <h2 id="workers-h" className="mb-2 text-base font-semibold">
                    Workers
                </h2>
                {groups.length === 0 && <p data-testid="no-agents">No agents yet.</p>}
                {groups.map((g) => (
                    <section key={g.id} aria-label={g.title} data-testid={'group-' + g.id} className="mb-4">
                        <h3 className="heading mb-1">
                            {g.title} <span className="text-muted">({g.workers.length})</span>
                        </h3>
                        <ul className="space-y-2">
                            {g.workers.map((w) => (
                                <WorkerRow key={w.handle} w={w} now={now} onHold={onHold} busy={busy} />
                            ))}
                        </ul>
                    </section>
                ))}
            </section>
            <section aria-labelledby="lanes-h">
                <h2 id="lanes-h" className="mb-2 text-base font-semibold">
                    Lanes
                </h2>
                <LanesTable lanes={page.lanes} />
            </section>
        </div>
    );
}

function WorkerRow({ w, now, onHold, busy }: { w: Worker; now: Date; onHold: HoldAct; busy: boolean }) {
    const [reason, setReason] = useState('');
    const id = 'hold-' + w.handle;
    return (
        <li data-testid="worker-row" data-handle={w.handle} className="rounded-md border border-line bg-panel p-3">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <strong>{w.handle}</strong>
                {w.agent_kind && <span className="text-sm text-ink2">{w.agent_kind}</span>}
                {w.worker_label && <span className="text-sm text-ink2">{w.worker_label}</span>}
                <span className="text-sm text-muted">last seen {sinceWords(w.last_seen_at, now)}</span>
                {w.held && (
                    <span data-testid="held" className="pill pill-wait">
                        held{w.held.reason ? ': ' + w.held.reason : ''}
                    </span>
                )}
            </div>
            {w.attempts.length > 0 && (
                <ul className="mt-2 space-y-1 text-sm">
                    {w.attempts.map((a) => (
                        <li key={a.id} data-testid="attempt-row">
                            <Link href={'/t/' + a.task_key} className="font-medium text-accent">
                                {a.task_key}
                            </Link>{' '}
                            {a.task_title} · {a.state} ·{' '}
                            <HoldMark holder={leaseWords(a.lease_state)} state={a.lease_state} /> · heartbeat{' '}
                            {sinceWords(a.last_heartbeat_at, now)}
                            {a.nudge_count > 0 && ` · ${a.nudge_count} nudge${a.nudge_count === 1 ? '' : 's'}`}
                            {a.progress_note && <p className="text-ink2">{a.progress_note}</p>}
                        </li>
                    ))}
                </ul>
            )}
            <form
                className="mt-2 flex flex-wrap items-center gap-2 text-sm"
                onSubmit={(e) => {
                    e.preventDefault();
                    onHold(w.handle, !w.held, reason.trim());
                    setReason('');
                }}
            >
                <label htmlFor={id} className="text-ink2">
                    Reason
                </label>
                <input
                    id={id}
                    className="field h-8"
                    value={reason}
                    onChange={(e) => setReason(e.target.value)}
                    required={!w.held}
                />
                <button
                    type="submit"
                    disabled={busy}
                    className="btn"
                    aria-label={(w.held ? 'Unhold ' : 'Hold ') + w.handle}
                >
                    {w.held ? 'Unhold' : 'Hold'}
                </button>
            </form>
        </li>
    );
}

function LanesTable({ lanes }: { lanes: LaneRow[] }) {
    if (lanes.length === 0) return <p>No lanes.</p>;
    return (
        <table className="w-full text-left text-sm" data-testid="lanes">
            <thead>
                <tr className="heading">
                    <th scope="col">Lane</th>
                    <th scope="col">Eligible</th>
                    <th scope="col">Next</th>
                    <th scope="col">Open attempts</th>
                </tr>
            </thead>
            <tbody>
                {lanes.map((l) => (
                    <tr key={l.key} data-testid="lane-row" data-lane={l.key}>
                        <th scope="row">{l.name || l.key}</th>
                        <td>{l.eligible}</td>
                        <td>
                            {l.next ? (
                                <Link href={'/t/' + l.next.key} className="text-accent">
                                    {l.next.key}
                                </Link>
                            ) : (
                                '—'
                            )}
                        </td>
                        <td>
                            {leaseSummary(l.lease_states)}
                            {l.nobody_pulling && (
                                <strong data-testid="nobody-pulling" className="ml-2 text-wait">
                                    waiting — nobody pulling
                                </strong>
                            )}
                        </td>
                    </tr>
                ))}
            </tbody>
        </table>
    );
}
