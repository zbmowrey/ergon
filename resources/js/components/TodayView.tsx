import { Link } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { leaseWords } from '../lib/lease';
import { sinceWords } from '../lib/workers';
import {
    clockIn,
    dayWords,
    forWords,
    todayHref,
    type TodayPage,
    type TodaySection,
    type TodayTask,
    totalWords,
    type WaitingRow,
    waitWords,
    workerWords,
    workingWords,
} from '../lib/today';
import { HoldMark, PriorityMark, StatusMark } from './Marks';

interface Props {
    page: TodayPage;
    now: Date;
    /** The zone the address names; '' when the instance's is used. */
    zone: string;
    /** The browser's own zone, offered when the page reads another. */
    browserZone: string;
}

/** The Today view (07#3.8): what the day finished, and on the current day who works, what waits and what is next. */
export default function TodayView({ page, now, zone, browserZone }: Props) {
    if (page.problem) return <Problem words={page.problem} />;
    const { day, done, active, waiting, asked, next } = page;
    return (
        <>
            <div className="mb-4 flex flex-wrap items-end gap-x-4 gap-y-2 text-sm">
                <div>
                    <p className="text-base font-semibold" data-testid="day">
                        {dayWords(day.date)}
                    </p>
                    <p className="text-ink2" data-testid="as-of">
                        {day.zone} · read at {clockIn(page.as_of, day.zone)}
                    </p>
                </div>
                <nav aria-label="Day" className="flex flex-wrap items-center gap-2">
                    <Link href={todayHref(day.previous, zone)} className="btn btn-small">
                        ← Day before
                    </Link>
                    {!day.is_today && (
                        <>
                            <Link href={todayHref(day.next, zone)} className="btn btn-small">
                                Day after →
                            </Link>
                            <Link href={todayHref('', zone)} className="btn btn-small">
                                Today
                            </Link>
                        </>
                    )}
                    {browserZone && browserZone !== day.zone && (
                        <Link href={todayHref(day.is_today ? '' : day.date, browserZone)} className="link">
                            Use {browserZone}
                        </Link>
                    )}
                </nav>
            </div>
            <dl className="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-4" data-testid="totals">
                <Total label="Done" value={totalWords(done)} />
                {active && <Total label="Working" value={workingWords(active)} />}
                {waiting && <Total label="Waiting or blocked" value={totalWords(waiting)} />}
                {!done.problem && <Total label="Dropped" value={String(page.dropped)} />}
            </dl>
            <div className="grid items-start gap-4 lg:grid-cols-2">
                <Panel id="done" title="Done" section={done} empty="Nothing finished on this day.">
                    {(t) => (
                        <Row key={t.key} task={t} aside={clockIn(t.closed_at, day.zone)}>
                            {t.result ? (
                                <>
                                    {t.result.outcome !== 'done' && <p>Last result: {t.result.outcome}</p>}
                                    {t.result.summary && <p className="text-ink">{t.result.summary}</p>}
                                    <p>
                                        {workerWords(t.result)}
                                        {t.attempts > 1 && ` · ${t.attempts} attempts`}
                                    </p>
                                </>
                            ) : (
                                t.result === null && <p>Closed without a worker’s result</p>
                            )}
                        </Row>
                    )}
                </Panel>
                {active && waiting && next && (
                    <div className="grid gap-4">
                        <Panel id="active" title="Active work" section={active} empty="No worker holds a task.">
                            {(t) => (
                                <Row key={t.key} task={t} aside={'for ' + forWords(t.claimed_at, now)}>
                                    <p>{workerWords(t)}</p>
                                    <p>
                                        {t.state} · <HoldMark holder={`attempt ${t.number}`} state={t.lease_state} /> ·
                                        heartbeat {sinceWords(t.last_heartbeat_at, now)}
                                    </p>
                                    {t.lease_state === 'expired' && <p>{leaseWords('expired')}: may have stopped</p>}
                                    {t.progress_note && <p className="text-ink">{t.progress_note}</p>}
                                </Row>
                            )}
                        </Panel>
                        <WaitPanel id="waiting" title="Waiting or blocked" section={waiting} now={now} />
                        {asked && (asked.total > 0 || asked.problem) && (
                            <WaitPanel id="asked" title="Open questions on other tasks" section={asked} now={now} />
                        )}
                        <Panel id="next" title="Next in the queue" section={next} empty="No task is ready to claim.">
                            {(t) => (
                                <Row key={t.key} task={t} aside={<PriorityMark priority={t.priority} />}>
                                    {t.lane && <p>lane {t.lane}</p>}
                                </Row>
                            )}
                        </Panel>
                    </div>
                )}
            </div>
            <p className="mt-4 text-sm text-ink2" data-testid="gap">
                Only work claimed through Ergon is shown. Conductor’s scheduled jobs run outside it, and a plan
                Conductor keeps elsewhere may order the next tasks differently.
            </p>
        </>
    );
}

interface WaitProps {
    id: string;
    title: string;
    section: TodaySection<WaitingRow>;
    now: Date;
}

function WaitPanel({ id, title, section, now }: WaitProps) {
    return (
        <Panel id={id} title={title} section={section} empty="Nothing waits.">
            {(t) => (
                <Row key={t.key} task={t} aside={'for ' + forWords(t.since, now)}>
                    <p>
                        <StatusMark status={t.status} />
                        {waitWords(t) && ` · ${waitWords(t)}`}
                    </p>
                    {t.note && <p className="text-ink">{t.note}</p>}
                </Row>
            )}
        </Panel>
    );
}

function Problem({ words }: { words: string }) {
    return (
        <p
            role="alert"
            data-testid="problem"
            className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
        >
            ⚠ {words}
        </p>
    );
}

function Total({ label, value }: { label: string; value: string }) {
    return (
        <div className="panel p-3">
            <dt className="text-sm text-ink2">{label}</dt>
            <dd className="text-xl font-semibold">{value}</dd>
        </div>
    );
}

interface PanelProps<T> {
    id: string;
    title: string;
    section: TodaySection<T>;
    empty: string;
    children: (row: T) => ReactNode;
}

/** One list with its heading: its rows, why it could not be read, or that it is empty. */
function Panel<T>({ id, title, section, empty, children }: PanelProps<T>) {
    const left = section.total - section.items.length;
    return (
        <section aria-labelledby={id + '-h'} data-testid={'today-' + id} className="panel min-w-0 p-3">
            <h2 id={id + '-h'} className="mb-2 font-semibold">
                {title}
            </h2>
            {section.problem && <Problem words={section.problem} />}
            {!section.problem && section.items.length === 0 && <p className="text-sm text-ink2">{empty}</p>}
            <ul className="divide-y divide-line">{section.items.map(children)}</ul>
            {(left > 0 || section.more) && (
                <p className="mt-2 text-sm text-ink2">{left > 0 ? `${left} more not listed.` : 'More not listed.'}</p>
            )}
        </section>
    );
}

function Row({ task, aside, children }: { task: TodayTask; aside: ReactNode; children?: ReactNode }) {
    return (
        <li data-testid="today-row" className="py-2 text-sm">
            <div className="flex items-baseline justify-between gap-3">
                <p className="min-w-0 break-words">
                    <Link href={'/t/' + task.key} className="link key">
                        {task.key}
                    </Link>{' '}
                    <span className="font-medium">{task.title}</span>
                    {task.project && <span className="text-ink2"> · {task.project}</span>}
                </p>
                <span className="shrink-0 text-ink2">{aside}</span>
            </div>
            <div className="break-words text-ink2">{children}</div>
        </li>
    );
}
