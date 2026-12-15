import { describe, expect, it } from 'vite-plus/test';

import type { TaskRow } from '../components/TaskTable';
import { type BoardColumn, NO_HOLDER, NO_LANE, swimlanes } from './board';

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

    it('groups by holder: a row per holder with cards, the unheld row last, the lease state kept on the card', () => {
        const held = (key: string, holder: string | null, status: string): TaskRow => ({
            ...task(key, 'any', status),
            holder,
            lease_state: holder ? 'live' : null,
        });
        const columns: BoardColumn[] = [
            { status: 'ready', more: false, items: [held('H-1', null, 'ready')] },
            {
                status: 'in_progress',
                more: false,
                items: [held('H-2', 'zed', 'in_progress'), held('H-3', 'amy', 'in_progress')],
            },
        ];
        const rows = swimlanes(columns, ['any'], 'holder');
        expect(rows.map((r) => r.name)).toEqual(['amy', 'zed', NO_HOLDER]);
        expect(rows[0].columns.find((c) => c.status === 'in_progress')?.items.map((t) => t.key)).toEqual(['H-3']);
        expect(rows[2].columns.find((c) => c.status === 'ready')?.items.map((t) => t.key)).toEqual(['H-1']);
    });
});
