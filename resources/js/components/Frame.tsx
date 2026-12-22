import { Form, Link } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { stuckWords } from '../lib/flags';
import { type Counts, liveWord, openCount, STATUSES, waitingCount } from '../lib/statuses';
import type { Trouble as T } from '../lib/trouble';
import type { SavedView } from '../lib/views';
import NotLive from './NotLive';
import Trouble from './Trouble';
import ViewsBar from './ViewsBar';

/** The views of the dashboard (07#3); one not built yet shows its name without a link. */
export const VIEWS = [
    { id: 'today', label: 'Today', href: '/today', ready: true },
    { id: 'list', label: 'List', href: '/tasks', ready: true },
    { id: 'board', label: 'Board', href: '/board', ready: true },
    { id: 'waiting', label: 'Waiting on me', href: '/waiting', ready: true },
    { id: 'flow', label: 'Flow', href: '/flow', ready: true },
    { id: 'workers', label: 'Workers', href: '/workers', ready: true },
    { id: 'settings', label: 'Settings', href: '/settings', ready: true },
] as const;

export type ViewId = (typeof VIEWS)[number]['id'];

interface Props {
    view: ViewId;
    counts: Counts;
    /** How many tasks are stuck, from every view (O-08 criterion 4); absent until the page has read it. */
    stuck?: number;
    /** Echo's connection state and whether the page has been not live for too long (lib/live). */
    live: { status: string; notLive: boolean; updatedAt?: Date; trouble?: T | null; retry?: () => void };
    /** The saved views (07#8); the menu is shown when the page passes them. */
    views?: SavedView[];
    children?: ReactNode;
}

/** A count's pill: dimmed at zero, tinted when work waits on the owner or is blocked; the word and the number say it too (V-6). */
function countClass(status: string, n: number): string {
    if (n === 0) return 'pill text-muted hover:border-accent';
    if (status === 'needs_owner') return 'pill pill-wait hover:border-wait';
    if (status === 'blocked') return 'pill pill-stuck hover:border-stuck';
    return 'pill hover:border-accent';
}

/** The frame every view sits in (07#2): views, counts by status, the live indicator, Sign out. */
export default function Frame({ view, counts, stuck, live, views, children }: Props) {
    const word = liveWord(live.status, live.notLive);
    const isLive = word === 'Live';
    // A page that is not live or could not read the server shows what it has greyed, with the time
    // it was current; its counts are never shown as current while stale (O-07 criterion 6).
    const stale = live.notLive || Boolean(live.trouble);
    const asOf = live.updatedAt ?? new Date();

    return (
        <div className="flex min-h-screen flex-col">
            <header className="top">
                <span className="text-lg font-extrabold tracking-wide text-white">Ergon</span>
                <nav aria-label="Views">
                    <ul className="flex flex-wrap gap-0.5">
                        {VIEWS.map((v) => (
                            <li key={v.id}>
                                {v.ready ? (
                                    <Link
                                        href={v.href}
                                        aria-current={v.id === view ? 'page' : undefined}
                                        className="tab"
                                    >
                                        {v.label}
                                        {v.id === 'waiting' && (
                                            <>
                                                {' '}
                                                <strong data-testid="waiting-count">{waitingCount(counts)}</strong>
                                            </>
                                        )}
                                    </Link>
                                ) : (
                                    <span className="tab opacity-60" title="Coming soon">
                                        {v.label}
                                    </span>
                                )}
                            </li>
                        ))}
                    </ul>
                </nav>
                <p data-testid="live" role="status" className="ml-auto text-sm">
                    <span aria-hidden="true" className={isLive ? 'text-[#4ade80]' : 'text-[#fbbf24]'}>
                        {isLive ? '●' : '○'}
                    </span>{' '}
                    {word}
                </p>
                <Form action="/logout" method="post">
                    <button type="submit" className="tab cursor-pointer border border-hd-line">
                        Sign out
                    </button>
                </Form>
            </header>

            <nav aria-label="Counts by status" className="border-b border-line bg-panel px-4 py-2">
                <ul
                    data-testid="counts"
                    data-stale={stale ? 'true' : undefined}
                    className={'flex flex-wrap gap-1.5' + (stale ? ' stale' : '')}
                >
                    <li>
                        <Link href="/tasks" className="pill font-medium text-ink hover:border-accent">
                            Open <strong>{openCount(counts)}</strong>
                        </Link>
                    </li>
                    {STATUSES.map((s) => (
                        <li key={s.status}>
                            <Link
                                href={`/tasks?status=${s.status}`}
                                className={countClass(s.status, counts[s.status] ?? 0)}
                            >
                                {s.label} <strong>{counts[s.status] ?? 0}</strong>
                            </Link>
                        </li>
                    ))}
                    {stuck !== undefined && (
                        <li>
                            <Link
                                href="/tasks?attention=stuck"
                                data-testid="stuck-count"
                                className={'pill hover:border-stuck' + (stuck > 0 ? ' pill-stuck' : ' text-muted')}
                            >
                                <span aria-hidden="true">▲</span> Stuck <strong>{stuckWords(stuck)}</strong>
                            </Link>
                        </li>
                    )}
                    {stale && (
                        <li className="self-center text-xs text-ink2" data-testid="counts-stale">
                            counts and markers as of {asOf.toLocaleTimeString()}, not current
                        </li>
                    )}
                </ul>
            </nav>

            {live.trouble && (
                <Trouble trouble={live.trouble} currentAt={asOf} onRetry={live.retry ?? (() => undefined)} />
            )}
            {live.notLive && <NotLive updatedAt={live.updatedAt} />}

            <main
                data-stale={stale ? 'true' : undefined}
                className={'mx-auto w-full max-w-[1600px] flex-1 px-4 py-4' + (stale ? ' stale' : '')}
            >
                {views && <ViewsBar views={views} />}
                {children}
            </main>
        </div>
    );
}
