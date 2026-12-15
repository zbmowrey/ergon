import { Head, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import BoardView from '../components/BoardView';
import Frame from '../components/Frame';
import type { BoardColumn } from '../lib/board';
import { useLive } from '../lib/live';
import type { Targets } from '../lib/moves';
import type { Counts } from '../lib/statuses';

interface Props {
    counts: Counts;
    board: { columns: BoardColumn[]; problem: string; closed_window_days: number };
    lanes: string[];
    targets: Targets;
}

const TICK_MS = 30_000;

export default function Board({ counts, board, lanes, targets }: Props) {
    const live = useLive();
    const { url } = usePage();
    const by =
        new URLSearchParams(url.includes('?') ? url.slice(url.indexOf('?')) : '').get('by') === 'lane'
            ? 'lane'
            : 'none';
    const [now, setNow] = useState(() => new Date());
    useEffect(() => {
        const timer = window.setInterval(() => setNow(new Date()), TICK_MS);
        return () => window.clearInterval(timer);
    }, []);

    return (
        <>
            <Head title="Board" />
            <Frame view="board" counts={counts} live={live}>
                <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
                    <h1 className="text-xl font-semibold">Board</h1>
                    <label className="flex items-center gap-2 text-sm text-ink2">
                        Swimlanes{' '}
                        <select
                            className="field h-8"
                            value={by}
                            onChange={(e) =>
                                router.get('/board', e.target.value === 'lane' ? { by: 'lane' } : {}, {
                                    preserveScroll: true,
                                })
                            }
                        >
                            <option value="none">None</option>
                            <option value="lane">Lane</option>
                        </select>
                    </label>
                </div>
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
