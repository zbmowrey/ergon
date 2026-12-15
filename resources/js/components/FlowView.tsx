import { Link } from '@inertiajs/react';
import type { ReactNode } from 'react';

import {
    type Count,
    type FlowPage,
    type Measure,
    periodSearch,
    statTrend,
    tasksHref,
    trendWords,
    valueWords,
} from '../lib/flow';
import { statusLabel } from '../lib/statuses';

const CHOICES = [7, 30, 90] as const;

/** A count that links to the List of the tasks it counted (O-20 criterion 3). */
function Counted({ c, label }: { c: Count; label?: ReactNode }) {
    if (c.n === 0) return <span className="text-muted">0</span>;
    return (
        <Link href={tasksHref(c.keys)} data-testid="counted" className="font-semibold underline">
            {label ?? c.n}
        </Link>
    );
}

function MeasureTable({ caption, first, rows }: { caption: string; first: string; rows: Measure[] }) {
    return (
        <div className="panel mb-4 overflow-x-auto">
            <table className="rows">
                <caption className="p-2 text-left font-semibold">{caption}</caption>
                <thead>
                    <tr>
                        <th scope="col">{first}</th>
                        <th scope="col">Median</th>
                        <th scope="col">85th percentile</th>
                        <th scope="col">Tasks counted</th>
                        <th scope="col">Against the previous period</th>
                    </tr>
                </thead>
                <tbody>
                    {rows.map((m) => (
                        <tr key={m.id} data-testid="measure-row">
                            <td className="font-medium">{m.label}</td>
                            <td data-testid="median">{valueWords(m.stat, m.stat.median_seconds)}</td>
                            <td data-testid="p85">{valueWords(m.stat, m.stat.p85_seconds)}</td>
                            <td>
                                <Counted c={{ id: m.id, n: m.stat.n, keys: m.stat.keys }} label={`n = ${m.stat.n}`} />
                            </td>
                            <td data-testid="trend">{statTrend(m)}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}

/** The period choices: 7, 30 or 90 days, or a date range, each keeping the List's filters (07#3.5). */
function PeriodBar({ search, days }: { search: string; days: number }) {
    const params = new URLSearchParams(search);
    const ranged = params.has('from');
    return (
        <nav aria-label="Period" className="mb-4 flex flex-wrap items-end gap-3">
            <ul className="flex gap-1.5">
                {CHOICES.map((d) => (
                    <li key={d}>
                        <Link
                            href={`/flow${periodSearch(search, { days: String(d), from: null, to: null })}`}
                            aria-current={!ranged && days === d ? 'page' : undefined}
                            className={'pill' + (!ranged && days === d ? ' font-semibold' : '')}
                        >
                            {d} days
                        </Link>
                    </li>
                ))}
            </ul>
            <form action="/flow" method="get" className="flex flex-wrap items-end gap-2 text-sm">
                {[...params.entries()]
                    .filter(([k]) => k !== 'days' && k !== 'from' && k !== 'to')
                    .map(([k, v], i) => (
                        <input key={`${k}-${i}`} type="hidden" name={k} value={v} />
                    ))}
                <label className="flex flex-col">
                    From
                    <input type="date" name="from" required defaultValue={params.get('from') ?? ''} className="field" />
                </label>
                <label className="flex flex-col">
                    To
                    <input type="date" name="to" required defaultValue={params.get('to') ?? ''} className="field" />
                </label>
                <button type="submit" className="btn">
                    Show range
                </button>
            </form>
        </nav>
    );
}

/** The Flow page's numbers (07#3.5): throughput, cycle, lead and wait, WIP, time in status, flags. */
export default function FlowView({ flow, search }: { flow: FlowPage; search: string }) {
    if (flow.problem) {
        return (
            <>
                <PeriodBar search={search} days={7} />
                <p
                    role="alert"
                    data-testid="flow-problem"
                    className="panel rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
                >
                    ⚠ {flow.problem}
                </p>
            </>
        );
    }
    const peak = Math.max(1, ...flow.days.map((d) => d.done.n));
    return (
        <>
            <PeriodBar search={search} days={flow.period.days} />
            <p className="mb-4 text-sm text-muted" data-testid="period">
                {flow.period.first} to {flow.period.last} ({flow.period.days} days), against the {flow.period.days} days
                before.
            </p>

            <section aria-labelledby="throughput" className="panel mb-4 overflow-x-auto">
                <h2 id="throughput" className="p-2 font-semibold">
                    Throughput: <Counted c={flow.done} label={`${flow.done.n} done`} />{' '}
                    <span data-testid="done-trend" className="text-sm font-normal text-muted">
                        {trendWords(flow.done.n, flow.previous_done, 'more', 'fewer')} (before: {flow.previous_done})
                    </span>
                </h2>
                <table className="rows">
                    <caption className="sr-only">Tasks done per day</caption>
                    <thead>
                        <tr>
                            <th scope="col">Day</th>
                            <th scope="col">Done</th>
                            <th scope="col">Claimed or in progress at the end of the day</th>
                        </tr>
                    </thead>
                    <tbody>
                        {flow.days.map((d) => (
                            <tr key={d.date} data-testid="day-row">
                                <td>{d.date}</td>
                                <td>
                                    <span
                                        aria-hidden="true"
                                        className="mr-2 inline-block h-3 bg-accent align-middle"
                                        style={{ width: `${(d.done.n / peak) * 8}rem` }}
                                    />
                                    <Counted c={d.done} />
                                </td>
                                <td>
                                    <Counted c={d.wip} />
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </section>

            <MeasureTable caption="Cycle time, lead time and wait before work" first="Number" rows={flow.measures} />

            <section aria-labelledby="wip" className="panel mb-4 overflow-x-auto">
                <h2 id="wip" className="p-2 font-semibold">
                    Work in progress now: {flow.active_wip} claimed or in progress
                </h2>
                <ul className="flex flex-wrap gap-1.5 p-2">
                    {flow.wip_now.length === 0 && <li className="text-muted">Nothing open.</li>}
                    {flow.wip_now.map((c) => (
                        <li key={c.id} className="pill" data-testid="wip-status">
                            {statusLabel(c.id)} <Counted c={c} />
                        </li>
                    ))}
                </ul>
            </section>

            {flow.in_status.length > 0 ? (
                <MeasureTable
                    caption="Time in status (completed stays that ended in the period)"
                    first="Status"
                    rows={flow.in_status.map((m) => ({ ...m, label: statusLabel(m.id) }))}
                />
            ) : (
                <p className="panel empty mb-4" data-testid="no-stays">
                    No stay in a status ended in this period.
                </p>
            )}

            <section aria-labelledby="flags" className="panel mb-4">
                <h2 id="flags" className="p-2 font-semibold">
                    Open tasks by flag
                </h2>
                <ul className="flex flex-wrap gap-1.5 p-2">
                    {flow.flags.length === 0 && <li className="text-muted">No flag is set.</li>}
                    {flow.flags.map((c) => (
                        <li key={c.id} className="pill" data-testid="flag-count">
                            {c.id.replaceAll('_', ' ')} <Counted c={c} />
                        </li>
                    ))}
                </ul>
            </section>
        </>
    );
}
