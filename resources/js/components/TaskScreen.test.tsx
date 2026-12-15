import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { TaskPageProps } from '../lib/task';
import { postFailure, postHandlers } from './TaskActions';
import TaskScreen from './TaskScreen';
import { CloseLink } from './TaskView';

// W5-17: the task page when the task goes away or a read fails, closing it, and a comment that did not post.

const at = new Date('2026-12-15T12:00:00Z');
const page: TaskPageProps = {
    requested: 'ERG-7',
    tab: 'task',
    task: { key: 'ERG-7', title: 'Build it', status: 'ready' },
    missing: null,
    problems: [],
    timeline: {
        entries: [{ kind: 'event', at: '2026-12-15T10:00:00Z', who: 'claude', action: 'task.create' }],
        more: false,
    },
};
const screen = (over: Partial<Parameters<typeof TaskScreen>[0]>) =>
    renderToStaticMarkup(
        <TaskScreen
            props={page}
            gone={false}
            shownAt={at}
            trouble={null}
            notLive={false}
            onRetry={() => undefined}
            {...over}
        />,
    );

describe('TaskScreen', () => {
    it('O03_AC4 a task deleted while open says so and keeps what it showed, marked not current', () => {
        const html = screen({ gone: true });
        expect(html).toContain('data-testid="gone"');
        expect(html).toContain('ERG-7 is no longer there');
        expect(html).toContain('Build it');
        expect(html).toContain('data-stale="true"');
    });

    it('O03_AC4 a lost connection keeps the page, greyed, with the time it was current', () => {
        const html = screen({ notLive: true });
        expect(html).toContain('data-testid="not-live"');
        expect(html).toContain('Build it');
        expect(html).toContain('data-stale="true"');
    });

    it('O04_AC6 history that cannot be read says so in words with a Retry and keeps what it showed', () => {
        const html = screen({ trouble: { kind: 'unreachable', since: at } });
        expect(html).toContain('Could not reach Ergon.');
        expect(html).toContain('>Retry</button>');
        expect(html).toContain('task.create');
        expect(html).toContain('data-stale="true"');
        expect(screen({})).not.toContain('stale');
    });
});

describe('closing', () => {
    it('O03_AC5 the page has a Close that Escape also triggers', () => {
        const html = renderToStaticMarkup(<CloseLink />);
        expect(html).toContain('data-testid="close"');
        expect(html).toContain('aria-keyshortcuts="Escape"');
        expect(html).toContain('href="/tasks"');
    });
});

describe('posting a comment', () => {
    it('O14_AC3 a post lost to the connection says so and keeps the text', () => {
        const said: string[] = [];
        const h = postHandlers((w) => said.push(w));
        h.onStart();
        expect(h.onNetworkError()).toBe(false);
        expect(h.onHttpException()).toBe(false);
        expect(said).toEqual(['', postFailure('unreachable'), postFailure('server')]);
        expect(postFailure('unreachable')).toContain('connection was lost. Your text is kept');
    });
});
