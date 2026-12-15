import type { SavedView } from '../lib/views';
import { Head, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import BoardView from '../components/BoardView';
import FilterBar from '../components/FilterBar';
import Frame from '../components/Frame';
import type { BoardColumn } from '../lib/board';
import { useLive } from '../lib/live';
import type { Targets } from '../lib/moves';
import type { Counts } from '../lib/statuses';
import { type Filters, filtersFrom } from '../lib/task-query';

interface Props {
    views?: SavedView[];
    counts: Counts;
    stuck?: number;
    board: { columns: BoardColumn[]; problem: string; closed_window_days: number; filtered?: boolean };
    lanes: string[];
    tags?: string[];
    targets: Targets;
}

const TICK_MS = 30_000;

/** The List's filters the Board honours (O-07 criterion 5). */
const BOARD_FILTERS = ['status', 'priority', 'lane', 'project', 'tag'] as const;

export default function Board({ views, counts, stuck, board, lanes, tags = [], targets }: Props) {
    const live = useLive();
    const { url } = usePage();
    const search = url.includes('?') ? url.slice(url.indexOf('?')) : '';
    const opened = new URLSearchParams(search).get('v');
    const asked = new URLSearchParams(search).get('by');
    const by = asked === 'lane' || asked === 'holder' ? asked : 'none';
    const all = filtersFrom(search);
    const filters: Filters = {};
    for (const n of BOARD_FILTERS) if (all[n]) filters[n] = all[n];
    const go = (next: Filters) =>
        router.get(
            '/board',
            { ...(by === 'none' ? next : { ...next, by }), ...(opened ? { v: opened } : {}) },
            { preserveState: true, preserveScroll: true },
        );
    const [now, setNow] = useState(() => new Date());
    useEffect(() => {
        const timer = window.setInterval(() => setNow(new Date()), TICK_MS);
        return () => window.clearInterval(timer);
    }, []);

    return (
        <>
            <Head title="Board" />
            <Frame view="board" views={views} counts={counts} stuck={stuck} live={live}>
                <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
                    <h1 className="text-xl font-semibold">Board</h1>
                    <label className="flex items-center gap-2 text-sm text-ink2">
                        Swimlanes{' '}
                        <select
                            className="field h-8"
                            value={by}
                            onChange={(e) =>
                                router.get(
                                    '/board',
                                    e.target.value === 'none' ? filters : { ...filters, by: e.target.value },
                                    {
                                        preserveScroll: true,
                                    },
                                )
                            }
                        >
                            <option value="none">None</option>
                            <option value="lane">Lane</option>
                            <option value="holder">Holder</option>
                        </select>
                    </label>
                </div>
                <FilterBar key={url} filters={filters} lanes={lanes} tags={tags} onChange={go} board />
                <BoardView
                    columns={board.columns}
                    counts={counts}
                    lanes={lanes}
                    by={by}
                    closedWindowDays={board.closed_window_days}
                    problem={board.problem}
                    now={now}
                    targets={targets}
                />
            </Frame>
        </>
    );
}
