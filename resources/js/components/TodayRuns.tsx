import type { ReactNode } from 'react';

import { clockIn, forWords, type RunRow, type TodayPage, type TodayRunsData } from '../lib/today';
import { feedWords, isSilent, runCounts, runMark, runWord } from '../lib/today-runs';
import { Panel } from './TodayPanel';

interface Props {
    runs: TodayRunsData;
    day: TodayPage['day'];
    /** When the server read the page: a page that stopped refreshing must not call a scheduler silent. */
    asOf: Date;
}

/** The scheduled jobs' runs (07#3.8, ERG-1639): open now, ended in the day, and how fresh the reports are. */
export default function TodayRuns({ runs, day, asOf }: Props) {
    const { open, ended } = runs;
    const never = !runs.last_report_at && !ended.problem;
    const counts = runCounts(runs, asOf);
    return (
        <section aria-labelledby="runs-h" data-testid="today-runs" className="mt-6">
            <h2 id="runs-h" className="font-semibold">
                Scheduled jobs
            </h2>
            {counts && (
                <p className="text-sm" data-testid="runs-counts">
                    {counts}
                </p>
            )}
            <p className="mb-2 text-sm text-ink2" data-testid="runs-feed">
                {feedWords(runs, asOf)} These are not tasks. A job that is due but has not started is not reported.
            </p>
            <div className="grid items-start gap-4 lg:grid-cols-2">
                {open && (
                    <Panel
                        id="runs-open"
                        title="Open now"
                        heading="h3"
                        section={open}
                        empty={never ? 'No reports yet.' : 'No open job is reported.'}
                    >
                        {(r) => (
                            <Run key={r.id} run={r} aside={'for ' + forWords(r.started_at, asOf)}>
                                {isSilent(r, asOf) && (
                                    <p className="text-stuck">
                                        ⚠ No report for {forWords(r.last_reported_at, asOf)}: may have stopped
                                    </p>
                                )}
                            </Run>
                        )}
                    </Panel>
                )}
                <Panel
                    id="runs-ended"
                    title={day.is_today ? 'Ended today' : 'Ended on this day'}
                    heading="h3"
                    section={ended}
                    empty={never ? 'No reports yet.' : 'No job is reported to have ended on this day.'}
                >
                    {(r) => (
                        <Run key={r.id} run={r} aside={r.ended_at && 'ended ' + clockIn(r.ended_at, day.zone)}>
                            {r.ended_at && <p>ran {forWords(r.started_at, new Date(r.ended_at))}</p>}
                        </Run>
                    )}
                </Panel>
            </div>
        </section>
    );
}

function Run({ run, aside, children }: { run: RunRow; aside: ReactNode; children: ReactNode }) {
    return (
        <li data-testid="run-row" className="py-2 text-sm">
            <div className="flex items-baseline justify-between gap-3">
                <p className="min-w-0 break-words">
                    <span className="font-medium">{run.title ?? run.job}</span>
                    {run.title && <span className="text-ink2"> · {run.job}</span>}
                </p>
                <span className="shrink-0 text-ink2">{aside}</span>
            </div>
            <div className="break-words text-ink2">
                <p>
                    <span className={'st st-' + runMark(run.state)}>
                        <i aria-hidden="true" />
                        {runWord(run.state)}
                    </span>{' '}
                    · {run.model ?? 'model not recorded'}
                </p>
                {run.outcome && <p className="text-ink">{run.outcome}</p>}
                {children}
            </div>
        </li>
    );
}
