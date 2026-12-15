import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import TaskActions, { CommentBox, Refusal } from './TaskActions';

// FT-h: the actions with a menu (data), with no menu (empty), and a refusal in words (error).

const task = { key: 'ERG-7', title: 'Build the actions', status: 'inbox', version: 3 };

describe('TaskActions', () => {
    it('offers the menu the server sent, a reason box and move up and down', () => {
        const html = renderToStaticMarkup(<TaskActions task={task} menu={['task.ready', 'task.block', 'task.drop']} />);
        expect(html).toContain('action="/t/ERG-7/status"');
        expect(html).toContain('<option value="task.ready" selected="">Ready</option>');
        expect(html).toContain('<option value="task.block">Block</option>');
        expect(html).not.toContain('task.reopen');
        expect(html).toContain('Reason (optional)');
        expect(html).toContain('action="/t/ERG-7/move"');
        expect(html).toContain('Move up');
        expect(html).toContain('Move down');
        expect(html).toContain('name="version" value="3"');
    });

    it('O15_AC6: offers delete with a required reason, and says a deleted task is hidden', () => {
        const closed = { ...task, status: 'done' };
        const html = renderToStaticMarkup(<TaskActions task={closed} menu={['task.delete', 'task.reopen']} />);
        expect(html).toContain('<option value="task.delete" selected="">Delete (hide from every list)</option>');
        expect(html).toContain('Reason (required)');
        expect(html).not.toContain('Deleted: hidden');
        const gone = renderToStaticMarkup(
            <TaskActions task={{ ...closed, deleted_at: '2026-12-15T12:00:00Z' }} menu={['task.restore']} />,
        );
        expect(gone).toContain('<option value="task.restore" selected="">Restore</option>');
        expect(gone).toContain('Deleted: hidden from every list, board and count.');
    });

    it('says when no change of status is open', () => {
        const html = renderToStaticMarkup(<TaskActions task={task} menu={[]} />);
        expect(html).toContain('No change of status is open from here.');
    });

    it('shows a refusal in words as an alert, and nothing without one', () => {
        expect(renderToStaticMarkup(<Refusal id="x" text="A task that is done cannot do that." />)).toContain(
            'role="alert"',
        );
        expect(renderToStaticMarkup(<Refusal id="x" />)).toBe('');
    });

    it('O14_AC2 O14_AC4 has a labelled comment box that takes a kind and no empty text', () => {
        const html = renderToStaticMarkup(<CommentBox taskKey="ERG-7" />);
        expect(html).toContain('action="/t/ERG-7/comments"');
        expect(html).toContain('<label for="comment-body"');
        expect(html).toMatch(/<textarea[^>]*required/);
        for (const kind of ['note', 'decision', 'tried', 'failed', 'worked', 'learned', 'next']) {
            expect(html).toContain('>' + kind + '</option>');
        }
        expect(html).not.toContain('>question</option>');
    });
});
