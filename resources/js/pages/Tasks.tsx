import type { SavedView } from '../lib/views';
import { Head, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import FilterBar from '../components/FilterBar';
import Frame from '../components/Frame';
import TaskTable, { type TaskRow } from '../components/TaskTable';
import { reload } from '../lib/background';
import { useLive } from '../lib/live';
import type { Counts } from '../lib/statuses';
import { type Filters, filtersFrom, refetchData } from '../lib/task-query';

interface Props {
    views?: SavedView[];
    counts: Counts;
    stuck?: number;
    page: { items: TaskRow[]; next_cursor: string; problem: string };
    lanes: string[];
    tags: string[];
}

// Relative times are re-rendered from the timestamps the page holds (07 V-3).
const TICK_MS = 30_000;

export default function Tasks({ views, counts, stuck, page, lanes, tags }: Props) {
    // A live refetch replaces the rows instead of appending them, keeping as many as are shown (W5-04).
    const live = useLive({
        refetch: (h) =>
            reload({
                only: ['page', 'counts', 'stuck'],
                reset: ['page'],
                data: refetchData(page.items.length),
                preserveUrl: true,
                ...h,
            }),
    });
    const { url } = usePage();
    const filters = filtersFrom(url.includes('?') ? url.slice(url.indexOf('?')) : '');
    const [now, setNow] = useState(() => new Date());
    useEffect(() => {
        const timer = window.setInterval(() => setNow(new Date()), TICK_MS);
        return () => window.clearInterval(timer);
    }, []);

    const opened = new URLSearchParams(url.includes('?') ? url.slice(url.indexOf('?')) : '').get('v');
    // The view word stays through a filter change, so the page can say "modified" (SV-1).
    const go = (next: Filters) =>
        router.get('/tasks', opened ? { ...next, v: opened } : next, { preserveState: true, preserveScroll: true });
    // Load more asks for the page alone with the next cursor; the items are appended and the address keeps the filters only.
    const loadMore = () => reload({ only: ['page'], data: { cursor: page.next_cursor }, preserveUrl: true });

    return (
        <>
            <Head title="Tasks" />
            <Frame view="list" views={views} counts={counts} stuck={stuck} live={live}>
                <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
                    <h1 className="text-xl font-semibold">Tasks</h1>
                    <a href="/new" className="btn btn-primary">
                        New task
                    </a>
                </div>
                <FilterBar key={url} filters={filters} lanes={lanes} tags={tags} onChange={go} />
                <TaskTable
                    rows={page.items}
                    problem={page.problem}
                    filtered={Object.keys(filters).some((n) => n !== 'sort')}
                    now={now}
                />
                {page.next_cursor && !page.problem && (
                    <button type="button" data-testid="load-more" onClick={loadMore} className="btn mt-4">
                        Load more
                    </button>
                )}
            </Frame>
        </>
    );
}
