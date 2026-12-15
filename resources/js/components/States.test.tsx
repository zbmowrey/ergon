import type { ComponentProps } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { STATUSES } from '../lib/statuses';
import BoardView from './BoardView';
import Frame from './Frame';
import TaskTable from './TaskTable';
import TaskView from './TaskView';
import WaitingLists from './WaitingLists';

// DOD-S-18 for each view: an empty state, an error state and an offline state, each in words. The
// loading state is the one every view shares: the server sends a page with its data, and a visit
// in flight shows Inertia's progress bar (app.tsx).

const now = new Date('2026-12-15T12:00:00Z');
const none = { items: [], more: false, problem: '' };
const failed = { items: [], more: false, problem: 'The service did not answer.' };
const board = (problem = '') =>
    renderToStaticMarkup(
        <BoardView
            columns={STATUSES.map((s) => ({ status: s.status, items: [], more: false }))}
            counts={{}}
            lanes={[]}
            by="none"
            closedWindowDays={7}
            problem={problem}
            now={now}
        />,
    );
const waiting = (s: typeof none) =>
    renderToStaticMarkup(<WaitingLists approvals={s} review={s} questions={s} now={now} onDecide={() => {}} />);
const task = (p: Partial<ComponentProps<typeof TaskView>>) =>
    renderToStaticMarkup(
        <TaskView {...({ requested: 'ERG-9', problems: [], ...p } as ComponentProps<typeof TaskView>)} />,
    );

describe('every view', () => {
    it('S30_AC4 has an empty, an error and an offline state in words', () => {
        // List
        expect(renderToStaticMarkup(<TaskTable rows={[]} filtered={false} now={now} />)).toContain('No tasks yet.');
        expect(renderToStaticMarkup(<TaskTable rows={[]} problem="bad sort" filtered now={now} />)).toContain(
            'role="alert"',
        );
        // Board
        expect(board()).toContain('>none<');
        expect(board('The service did not answer.')).toContain('role="alert"');
        // Waiting on me
        expect(waiting(none)).toContain('No task waits for your approval.');
        expect(waiting(failed)).toContain('role="alert"');
        // The task page: no such task, and a part that could not be read
        expect(task({ missing: { closest: [] } })).toContain('No task ERG-9');
        expect(
            task({ task: { key: 'ERG-9', title: 'T', status: 'inbox', version: 1, tags: [] }, problems: ['history'] }),
        ).toContain('Some of this task could not be read');
        // Offline: the frame every list view sits in (the task page shows the same banner, Task.tsx)
        const offline = renderToStaticMarkup(
            <Frame view="board" counts={{}} live={{ status: 'failed', notLive: true, updatedAt: now }} />,
        );
        expect(offline).toContain('data-testid="not-live"');
        expect(offline).toContain('Not live');
    });
});
