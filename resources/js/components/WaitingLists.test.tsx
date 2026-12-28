import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { TaskRow } from './TaskTable';
import WaitingLists, { type Section } from './WaitingLists';

const now = new Date('2026-12-15T12:00:00Z');
const row = (n: number, extra: Partial<TaskRow> = {}): TaskRow => ({
    id: `id-${n}`,
    key: `ERG-${n}`,
    title: `Task ${n}`,
    status: 'needs_owner',
    status_reason: 'approval',
    priority: 'high',
    status_changed_at: '2026-12-15T09:00:00Z',
    ...extra,
});
const section = (items: TaskRow[], extra: Partial<Section> = {}): Section => ({
    items,
    more: false,
    problem: '',
    ...extra,
});
const noQuestions = { items: [], more: false, problem: '' };
const render = (approvals: Section, review: Section) =>
    renderToStaticMarkup(
        <WaitingLists approvals={approvals} review={review} questions={noQuestions} now={now} onDecide={() => {}} />,
    );

describe('WaitingLists', () => {
    it('links to the next matching approvals with the encoded cursor', () => {
        const html = render(section([row(1)], { more: true, next_cursor: 'next+/=' }), section([]));
        expect(html).toContain('href="/waiting?approval_cursor=next%2B%2F%3D"');
        expect(html).toContain('Next approvals');
    });

    it('shows each approval with labelled approve and decline buttons and a note, and the tasks in review', () => {
        const html = render(section([row(1), row(2)], { more: true }), section([row(3, { status: 'in_review' })]));
        expect(html.match(/data-testid="approval-row"/g)).toHaveLength(2);
        expect(html).toContain('Approve ERG-1');
        expect(html).toContain('Decline ERG-2');
        expect(html).toContain('for="note-id-1"');
        expect(html).toContain('More wait than this page shows.');
        expect(html.match(/data-testid="review-row"/g)).toHaveLength(1);
        expect(html).toContain('href="/t/ERG-3"');
        expect(html).toContain('3 h');
        expect(html).toContain('No worker waits on an answer.');
        expect(html).toContain('action="/t/ERG-3/review"');
        expect(html).toContain('Accept ERG-3');
        expect(html).toContain('Request changes on ERG-3');
    });

    it('keeps literal JSON examples and omits only the empty custom object', () => {
        const brief = { goal: '{}', custom: {} };
        const html = render(section([row(201, { brief })], { more: true, next_cursor: 'third' }), section([]));
        expect(html).toContain('Approve ERG-201');
        expect(html).toContain('approval_cursor=third');
        expect(html).toContain('>{}</dd>');
        expect(html).not.toContain('custom');
    });

    it('shows the whole brief of an approval that needs a passkey', () => {
        const brief = {
            goal: 'Delete the old backups',
            prohibited: 'Anything newer than a year',
            repo: 'nas',
            description: 'Then push',
            review_required: false,
            custom: {},
        };
        const html = render(section([row(1, { brief })]), section([]));
        expect(html).toContain('Delete the old backups');
        expect(html).toContain('Prohibited');
        expect(html).toContain('Anything newer than a year');
        expect(html).toContain('Then push');
        expect(html).toContain('review required</dt><dd');
        expect(html).not.toContain('custom');
        expect(html).not.toContain('Known context');
        expect(html).not.toContain('changed after you opened');
        expect(render(section([row(1)]), section([]))).not.toContain('data-testid="brief"');
    });

    it('says when nothing waits', () => {
        const html = render(section([]), section([]));
        expect(html).toContain('No task waits for your approval.');
        expect(html).toContain('Nothing is in review.');
        expect(html).not.toContain('approval-row');
    });

    it('shows a refusal instead of rows', () => {
        const html = render(section([row(1)], { problem: 'forbidden.' }), section([]));
        expect(html).toContain('role="alert"');
        expect(html).toContain('forbidden.');
        expect(html).not.toContain('approval-row');
    });
});
