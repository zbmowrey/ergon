import { Form, Link } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { type Counts, liveWord, openCount, STATUSES, waitingCount } from '../lib/statuses';
import NotLive from './NotLive';

/** The views of the dashboard (07#3); one not built yet shows its name without a link. */
export const VIEWS = [
    { id: 'list', label: 'List', href: '/tasks', ready: true },
    { id: 'board', label: 'Board', href: '/board', ready: true },
    { id: 'waiting', label: 'Waiting on me', href: '/waiting', ready: true },
] as const;

export type ViewId = (typeof VIEWS)[number]['id'];

interface Props {
    view: ViewId;
    counts: Counts;
    /** Echo's connection state and whether the page has been not live for too long (lib/live). */
    live: { status: string; notLive: boolean; updatedAt?: Date };
    children?: ReactNode;
}

/** The frame every view sits in (07#2): views, counts by status, the live indicator, Sign out. */
export default function Frame({ view, counts, live, children }: Props) {
    const word = liveWord(live.status, live.notLive);
    const isLive = word === 'Live';

    return (
        <div className="flex min-h-screen flex-col">
            <header className="flex flex-wrap items-center gap-4 border-b border-gray-200 px-6 py-3">
                <span className="font-semibold">Ergon</span>
                <nav aria-label="Views">
                    <ul className="flex gap-3 text-sm">
                        {VIEWS.map((v) => (
                            <li key={v.id}>
                                {v.ready ? (
                                    <Link
                                        href={v.href}
                                        aria-current={v.id === view ? 'page' : undefined}
                                        className={v.id === view ? 'font-semibold underline' : 'underline'}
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
                                    <span className="text-gray-400" title="Coming soon">
                                        {v.label}
                                    </span>
                                )}
                            </li>
                        ))}
                    </ul>
                </nav>
                <p data-testid="live" role="status" className="ml-auto text-sm">
                    <span aria-hidden="true" className={isLive ? 'text-green-600' : 'text-amber-600'}>
                        {isLive ? '●' : '○'}
                    </span>{' '}
                    {word}
                </p>
                <Form action="/logout" method="post">
                    <button type="submit" className="text-sm underline">
                        Sign out
                    </button>
                </Form>
            </header>

            <nav aria-label="Counts by status" className="border-b border-gray-200 px-6 py-2">
                <ul data-testid="counts" className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
                    <li>
                        <Link href="/tasks" className="underline">
                            Open <strong>{openCount(counts)}</strong>
                        </Link>
                    </li>
                    {STATUSES.map((s) => (
                        <li key={s.status}>
                            <Link href={`/tasks?status=${s.status}`} className="underline">
                                {s.label} <strong>{counts[s.status] ?? 0}</strong>
                            </Link>
                        </li>
                    ))}
                </ul>
            </nav>

            {live.notLive && <NotLive updatedAt={live.updatedAt} />}

            <main className="flex-1 px-6 py-4">{children}</main>
        </div>
    );
}
