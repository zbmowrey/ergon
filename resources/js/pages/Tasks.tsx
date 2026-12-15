import { Head, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import FilterBar from '../components/FilterBar';
import Frame from '../components/Frame';
import TaskTable, { type TaskRow } from '../components/TaskTable';
import { useLive } from '../lib/live';
import type { Counts } from '../lib/statuses';
import { type Filters, filtersFrom, refetchData } from '../lib/task-query';

interface Props {
    counts: Counts;
    page: { items: TaskRow[]; next_cursor: string; problem: string };
    lanes: string[];
    tags: string[];
}

// Relative times are re-rendered from the timestamps the page holds (07 V-3).
const TICK_MS = 30_000;

export default function Tasks({ counts, page, lanes, tags }: Props) {
    // A live refetch replaces the rows instead of appending them, keeping as many as are shown (W5-04).
    const live = useLive({
        refetch: () =>
            router.reload({
                only: ['page', 'counts'],
                reset: ['page'],
                data: refetchData(page.items.length),
                preserveUrl: true,
            }),
    });
    const { url } = usePage();
    const filters = filtersFrom(url.includes('?') ? url.slice(url.indexOf('?')) : '');
    const [now, setNow] = useState(() => new Date());
    useEffect(() => {
        const timer = window.setInterval(() => setNow(new Date()), TICK_MS);
        return () => window.clearInterval(timer);
    }, []);

    const go = (next: Filters) => router.get('/tasks', next, { preserveState: true, preserveScroll: true });
    // Load more asks for the page alone with the next cursor; the items are appended and the address keeps the filters only.
    const loadMore = () => router.reload({ only: ['page'], data: { cursor: page.next_cursor }, preserveUrl: true });

    return (
        <>
            <Head title="Tasks" />
            <Frame view="list" counts={counts} live={live}>
                <h1 className="sr-only">Tasks</h1>
                <a href="/new" className="mb-3 inline-block text-sm underline">
                    New task
                </a>
                <FilterBar key={url} filters={filters} lanes={lanes} tags={tags} onChange={go} />
                <TaskTable
                    rows={page.items}
                    problem={page.problem}
                    filtered={Object.keys(filters).some((n) => n !== 'sort')}
                    now={now}
                />
                {page.next_cursor && !page.problem && (
                    <button
                        type="button"
                        data-testid="load-more"
                        onClick={loadMore}
                        className="mt-4 rounded border border-gray-300 px-3 py-1 text-sm"
                    >
                        Load more
                    </button>
                )}
            </Frame>
        </>
    );
}
