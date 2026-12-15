import type { Attempt } from '../lib/task';
import { at, leaseWords } from '../lib/lease';

/** The open attempt of a task: at most one (CL-13). */
export function openAttempt(attempts: Attempt[]): Attempt | undefined {
    return attempts.find((a) => a.state !== 'ended');
}

/** How an attempt stands in words (O-05 criteria 3 and 4): an open one by its lease, an ended one
 * by its outcome; an expired, released or cancelled one without a result says so. */
export function standing(a: Attempt): string {
    if (a.state !== 'ended') {
        const run = a.state === 'running' ? 'running' : a.state;
        return run + ' · ' + leaseWords(a.lease_state);
    }
    const when = at(a.ended_at);
    switch (a.outcome) {
        case 'expired':
            return 'Lease expired' + (when ? ' at ' + when : '') + '; no result';
        case 'cancelled':
            return 'Cancelled' + (when ? ' at ' + when : '') + '; no result';
        case 'released':
            return 'Released' + (when ? ' at ' + when : '') + (a.summary ? '' : '; no result');
        default:
            return (a.outcome ?? 'ended') + (when ? ' at ' + when : '');
    }
}

/** The task page's Attempts section (07#5 item 7, O-05): one entry per attempt, newest first. */
export default function AttemptsSection({ attempts }: { attempts: Attempt[] }) {
    return (
        <section aria-label="Attempts" className="panel flex flex-col gap-2 p-4">
            <h2 className="heading">Attempts</h2>
            {attempts.length === 0 ? (
                <p className="text-sm text-muted">No attempts yet: nobody has claimed this task.</p>
            ) : (
                <ol className="flex flex-col gap-3">
                    {attempts.map((a) => (
                        <AttemptEntry key={a.id} a={a} />
                    ))}
                </ol>
            )}
        </section>
    );
}

function AttemptEntry({ a }: { a: Attempt }) {
    const open = a.state !== 'ended';
    const who = [a.holder, a.worker_label, a.model].filter(Boolean).join(' · ');
    return (
        <li data-testid="attempt" className="rounded-md border border-line p-3 text-sm">
            <p>
                <strong>Attempt {a.number}</strong> · {who}
            </p>
            <p data-testid="attempt-standing">{standing(a)}</p>
            <p className="text-xs text-muted">
                Claimed {at(a.claimed_at)}
                {a.started_at && <> · started {at(a.started_at)}</>}
                {a.ended_at && <> · ended {at(a.ended_at)}</>}
            </p>
            {open ? (
                <p className="text-xs">
                    Last heartbeat: {a.last_heartbeat_at ? at(a.last_heartbeat_at) : 'none yet'}
                    {a.progress_note && <> · Progress: {a.progress_note}</>}
                    {a.nudge_count > 0 && <> · nudged {a.nudge_count}×</>}
                </p>
            ) : (
                a.summary && <p data-testid="attempt-summary">{a.summary}</p>
            )}
            <Details a={a} />
        </li>
    );
}

/** What the attempt was told and its full result, behind a disclosure. */
function Details({ a }: { a: Attempt }) {
    const changed = a.changed ?? [];
    const commits = a.commits ?? [];
    const findings = a.findings ?? [];
    return (
        <details className="mt-1">
            <summary className="link inline-block cursor-pointer text-xs leading-6">
                What it was told and what it reported
            </summary>
            <div className="mt-1 flex flex-col gap-1 text-xs">
                {a.end_note && <p>End note: {a.end_note}</p>}
                {a.verified && <p>Verified: {a.verified}</p>}
                {changed.length > 0 && (
                    <div>
                        Changed:
                        <ul className="list-disc pl-5">
                            {changed.map((c) => (
                                <li key={(c.repo ?? '') + c.path}>
                                    {c.repo ? c.repo + ':' : ''}
                                    {c.path}
                                    {c.note ? ' (' + c.note + ')' : ''}
                                </li>
                            ))}
                        </ul>
                    </div>
                )}
                {commits.length > 0 && (
                    <div>
                        Commits:
                        <ul className="list-disc pl-5">
                            {commits.map((c) => (
                                <li key={c.sha}>
                                    {c.url ? (
                                        <a href={c.url} className="underline">
                                            {c.sha.slice(0, 7)}
                                        </a>
                                    ) : (
                                        c.sha.slice(0, 7)
                                    )}
                                    {c.title ? ' ' + c.title : ''}
                                </li>
                            ))}
                        </ul>
                    </div>
                )}
                {findings.length > 0 && (
                    <div>
                        Findings:
                        <ul className="list-disc pl-5">
                            {findings.map((f) => (
                                <li key={f}>{f}</li>
                            ))}
                        </ul>
                    </div>
                )}
                {a.next && <p>Next: {a.next}</p>}
                <p>Contract it was told:</p>
                <pre className="whitespace-pre-wrap" data-testid="attempt-contract">
                    {a.contract_snapshot ? JSON.stringify(a.contract_snapshot, null, 2) : 'none recorded'}
                </pre>
            </div>
        </details>
    );
}
