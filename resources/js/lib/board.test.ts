import { describe, expect, it } from 'vite-plus/test';

import type { TaskRow } from '../components/TaskTable';
import { type BoardColumn, NO_LANE, swimlanes } from './board';

const task = (key: string, lane: string | null, status = 'inbox'): TaskRow => ({
    id: key,
    key,
    title: key,
    status,
    priority: 'normal',
    lane,
    status_changed_at: '2026-01-01T00:00:00Z',
});
const cols: BoardColumn[] = [
    { status: 'inbox', more: false, items: [task('A-1', 'sonnet'), task('A-2', null)] },
    { status: 'ready', more: false, items: [task('A-3', 'opus', 'ready')] },
];

describe('swimlanes', () => {
    it('keeps one row of the columns when not grouped', () => {
        const rows = swimlanes(cols, ['sonnet'], 'none');
        expect(rows).toHaveLength(1);
        expect(rows[0].columns).toBe(cols);
    });

    it('shows every lane, even with no cards, and a row for cards with no lane', () => {
        const rows = swimlanes(cols, ['sonnet', 'opus', 'haiku'], 'lane');
        expect(rows.map((r) => r.name)).toEqual(['sonnet', 'opus', 'haiku', NO_LANE]);
        expect(rows[0].columns[0].items.map((t) => t.key)).toEqual(['A-1']);
        expect(rows[2].columns.every((c) => c.items.length === 0)).toBe(true);
        expect(rows[3].columns[0].items.map((t) => t.key)).toEqual(['A-2']);
    });
});
