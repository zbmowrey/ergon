import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import TaskTable, { type TaskRow } from './TaskTable';

const now = new Date('2026-12-15T12:00:00Z');
const row = (n: number, extra: Partial<TaskRow> = {}): TaskRow => ({
    id: `id-${n}`,
    key: `ERG-${n}`,
    title: `Task ${n}`,
    status: 'blocked',
    status_reason: 'attempt_failed',
    priority: 'high',
    lane: 'opus',
    project: 'ergon',
    tags: ['a', 'b', 'c', 'd', 'e'],
    status_changed_at: '2026-12-15T09:00:00Z',
    ...extra,
});

describe('TaskTable', () => {
    it('O01_AC1 shows a row per task with its key linked, status words, first three tags and time in status', () => {
        const html = renderToStaticMarkup(
            <TaskTable rows={[row(1), row(2, { tags: null, lane: null })]} filtered={false} now={now} />,
        );
        expect(html.match(/data-testid="task-row"/g)).toHaveLength(2);
        expect(html).toContain('href="/t/ERG-1"');
        expect(html).toContain('Blocked · attempt_failed');
        expect(html).toContain('a, b, c +2');
        expect(html).toContain('3 h');
    });

    it('shows the holder and lease state of an open attempt, and nothing without one (W5-08)', () => {
        const html = renderToStaticMarkup(
            <TaskTable
                rows={[row(1, { holder: 'worker-2', lease_state: 'late' }), row(2)]}
                filtered={false}
                now={now}
            />,
        );
        expect(html).toContain('worker-2 · heartbeat late');
        expect(html.match(/data-testid="holder"><\/td>/g)).toHaveLength(1);
    });

    it('O01_AC4 says why it is empty: no tasks at all, or none for these filters', () => {
        expect(renderToStaticMarkup(<TaskTable rows={[]} filtered={false} now={now} />)).toContain('No tasks yet.');
        expect(renderToStaticMarkup(<TaskTable rows={[]} filtered now={now} />)).toContain(
            'No tasks match these filters.',
        );
    });

    it('O16_AC3 offers no drag on the List, whatever its sort: reordering by hand is the Board', () => {
        const html = renderToStaticMarkup(<TaskTable rows={[row(1), row(2)]} filtered={false} now={now} />);
        expect(html).not.toContain('draggable');
    });

    it('shows the problem instead of rows when the address could not be read', () => {
        const html = renderToStaticMarkup(<TaskTable rows={[row(1)]} problem="sort takes order." filtered now={now} />);
        expect(html).toContain('role="alert"');
        expect(html).toContain('sort takes order.');
        expect(html).not.toContain('task-row');
    });
});
