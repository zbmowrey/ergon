import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { TaskPageProps } from '../lib/task';
import TaskView, { TextDiff } from './TaskView';

// FT-h: the task page's component with data, empty and error. Rendered to HTML on the server, as
// the page's first visit is.

const base: TaskPageProps = { requested: 'ERG-7', tab: 'task', task: null, missing: null, problems: [] };

const full: TaskPageProps = {
    ...base,
    task: {
        key: 'ERG-7',
        title: 'Build the task page',
        status: 'blocked',
        status_reason: 'waiting_external',
        blocked_on: 'the frame PR',
        priority: 2,
        lane: 'opus',
        owner_words: 'Show me everything about one task.',
        goal: 'A task page at /t/{key}',
        tags: ['ui', 'w5'],
        custom: {},
    },
    relations: {
        parents: [{ key: 'ERG-1', title: 'Dashboard', status: 'in_progress' }],
        children: [{ key: 'ERG-9', title: 'Brief tab', status: 'done' }],
        links: [
            {
                id: 'l-1',
                kind: 'depends_on',
                inbound: false,
                note: 'needs the frame',
                other: { key: 'ERG-5', title: 'Frame', status: 'ready' },
            },
        ],
    },
    timeline: {
        entries: [
            {
                kind: 'comment',
                at: '2026-12-15T02:00:00Z',
                who: 'claude',
                comment_kind: 'note',
                body: 'Started on it.',
            },
            {
                kind: 'event',
                at: '2026-12-15T01:00:00Z',
                who: 'owner',
                action: 'task.block',
                surface: 'ui',
                break_glass: true,
                from_status: 'ready',
                to_status: 'blocked',
                changes: [{ field: 'blocked_on', before: null, after: 'the frame PR' }],
                reason: 'frame first',
            },
        ],
        more: false,
    },
    attachments: [
        {
            id: 'a1',
            kind: 'file',
            role: 'context',
            title: null,
            url: null,
            path: null,
            file_name: 'sketch.png',
            media_type: 'image/png',
            size_bytes: 2048,
            href: '/attachments/a1/content',
            opens: true,
            added_by: 'owner',
            created_at: '2026-12-15T00:00:00Z',
        },
    ],
    brief: '# ERG-7 Build the task page',
};

describe('TaskView', () => {
    it('O03_AC1 O03_AC3 O04_AC1 O04_AC4 shows every section of a task with data, related tasks as links to their pages', () => {
        const html = renderToStaticMarkup(<TaskView {...full} />);
        for (const text of [
            'Build the task page',
            'Status: <strong>blocked</strong> · waiting_external',
            'Blocked on: the frame PR',
            'Show me everything about one task.',
            'A task page at /t/{key}',
            'ui, w5',
            'href="/t/ERG-1"',
            'href="/t/ERG-9"',
            'depends_on',
            'needs the frame',
            'Started on it.',
            'break-glass',
            'Status ready → blocked',
            'blocked_on: none → the frame PR',
            'Reason: frame first',
            'sketch.png',
            '2.0 kB',
            'aria-selected="true"',
        ]) {
            expect(html).toContain(text);
        }
        expect(html).not.toContain('could not be read');
        expect(html).not.toContain('# ERG-7 Build the task page');
    });

    it('links a stored file to its bytes and says what a click does (ERG-2046)', () => {
        const file = full.attachments![0]!;
        const show = (a: Partial<typeof file>) =>
            renderToStaticMarkup(<TaskView {...full} attachments={[{ ...file, ...a }]} />);
        const picture = show({});
        expect(picture).toMatch(/<a href="\/attachments\/a1\/content"[^>]*target="_blank"[^>]*>sketch\.png<\/a>/);
        expect(picture).toContain('opens in a new tab');
        const page = show({ file_name: 'page.html', opens: false });
        expect(page).toMatch(/<a href="\/attachments\/a1\/content"[^>]*>page\.html<\/a>/);
        expect(page).not.toContain('target="_blank"');
        expect(page).toContain('downloads');
        const none = { href: null, opens: false };
        const path = show({ ...none, kind: 'path', file_name: null, size_bytes: null, path: 'docs/a.pdf' });
        expect(path).not.toMatch(/<a [^>]*>docs\/a\.pdf/);
        expect(path).toContain('path only, not stored in Ergon');
        const web = show({ ...none, kind: 'link', file_name: null, url: 'https://example.com/a' });
        expect(web).toContain('<a href="https://example.com/a"');
        expect(show({ ...none, kind: 'link', file_name: null, url: '[redacted]' })).not.toMatch(
            /<a [^>]*>\[redacted\]/,
        );
        const redacted = show(none);
        expect(redacted).not.toMatch(/<a [^>]*>sketch\.png/);
        expect(redacted).toContain('content removed');
    });

    it('says who holds the task in the header and lists its attempts (W5-08)', () => {
        const attempt = {
            id: 'a-1',
            number: 1,
            state: 'running',
            outcome: null,
            holder: 'worker-2',
            claimed_by: 'worker-2',
            lane: 'opus',
            worker_label: null,
            model: null,
            agent_kind: null,
            claimed_at: '2026-12-15T14:00:00Z',
            started_at: null,
            lease_expires_at: null,
            lease_state: 'live',
            last_heartbeat_at: null,
            heartbeat_count: 0,
            progress_note: null,
            progress_at: null,
            nudge_count: 0,
            ended_at: null,
            ended_by: null,
            end_note: null,
        };
        const html = renderToStaticMarkup(<TaskView {...full} attempts={[attempt]} />);
        expect(html).toContain('Held by worker-2 · lease live');
        expect(html).toContain('Attempt 1');
        expect(renderToStaticMarkup(<TaskView {...full} />)).toContain('No attempts yet');
    });

    it('shows the brief on the brief tab', () => {
        const html = renderToStaticMarkup(<TaskView {...full} tab="brief" />);
        expect(html).toContain('# ERG-7 Build the task page');
        expect(html).not.toContain('Comments and history');
    });

    it('O03_AC2 says what is empty for a bare task', () => {
        const html = renderToStaticMarkup(
            <TaskView
                {...base}
                task={{ key: 'ERG-7', title: 'Bare', status: 'draft', tags: [], custom: {} }}
                relations={{ parents: [], children: [], links: [] }}
                timeline={{ entries: [], more: false }}
                attachments={[]}
                brief=""
            />,
        );
        expect(html).toContain('None recorded.');
        expect(html).toContain('Empty fields: Goal, Scope');
        expect(html).toContain('No parent, children or links.');
        expect(html).toContain('No comments or history yet.');
        expect(html).toContain('No attachments.');
        expect(html).not.toContain('Work contract');
    });

    it('says a key names no task, with the closest keys', () => {
        const html = renderToStaticMarkup(<TaskView {...base} requested="ERG-999" missing={{ closest: ['ERG-99'] }} />);
        expect(html).toContain('No task ERG-999');
        expect(html).toContain('href="/t/ERG-99"');
        expect(html).toContain('href="/tasks"');
    });

    it('shows a read that failed in words, as an alert', () => {
        const html = renderToStaticMarkup(<TaskView {...full} problems={['history: forbidden']} />);
        expect(html).toContain('role="alert"');
        expect(html).toContain('history: forbidden');
        expect(html).toContain('Build the task page');
    });
});

describe('the history of a task (W5-17)', () => {
    it('O04_AC2 a status change says how long the task was in the status it left', () => {
        const html = renderToStaticMarkup(
            <TaskView
                {...base}
                task={{ key: 'ERG-7', title: 'T', status: 'in_progress', created_at: '2026-12-15T08:00:00Z' }}
                timeline={{
                    entries: [
                        {
                            kind: 'event',
                            at: '2026-12-15T11:00:00Z',
                            who: 'claude',
                            action: 'task.start',
                            from_status: 'ready',
                            to_status: 'in_progress',
                        },
                        {
                            kind: 'event',
                            at: '2026-12-15T09:00:00Z',
                            who: 'owner',
                            action: 'task.ready',
                            from_status: 'inbox',
                            to_status: 'ready',
                        },
                    ],
                    more: false,
                }}
            />,
        );
        expect(html).toContain('after 2 h in ready');
        expect(html).toContain('after 1 h in inbox');
    });

    it('O04_AC3 a long text change is drawn as removed and added parts', () => {
        const long = 'y'.repeat(150);
        const html = renderToStaticMarkup(<TextDiff field="description" before={long + 'A'} after={long + 'B'} />);
        expect(html).toContain('description changed');
        expect(html).toContain('removed: </span>A</del>');
        expect(html).toContain('added: </span>B</ins>');
        expect(html).not.toContain(long);
    });
});
