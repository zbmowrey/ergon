import type { ComponentProps } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { afterSave } from '../lib/comment-draft';
import CommentEdit from './CommentEdit';
import type { Entry } from '../lib/task';
import TaskView from './TaskView';

// W5-14: a comment of the signed-in owner gets an Edit button; the editor sends the comment's id
// and version to /t/{key}/comments/edit.

describe('CommentEdit', () => {
    it('keeps later typing on the confirmed revision after a delayed save', () => {
        const sent = { body: 'submitted', version: 1 };
        const later = { body: 'later text', version: 1 };
        expect(afterSave(later, sent, 'original')).toEqual({ body: 'later text', version: 2 });
        expect(afterSave(later, sent, 'submitted')).toEqual(later);
        expect(afterSave(sent, sent, 'original')).toBeNull();
        expect(afterSave(null, sent, 'original')).toBeNull();
    });

    it('offers an Edit button before the editor opens', () => {
        const html = renderToStaticMarkup(<CommentEdit taskKey="ERG-7" id="c-1" version={2} body="First words" />);
        expect(html).toContain('aria-label="Edit this comment"');
        expect(html).not.toContain('<textarea');
    });
});

describe('the timeline', () => {
    const base = {
        requested: 'ERG-7',
        task: { key: 'ERG-7', title: 'T', status: 'inbox', version: 1, tags: [] },
        problems: [],
    };
    const entries: Entry[] = [
        {
            kind: 'comment' as const,
            id: 'c-1',
            version: 2,
            mine: true,
            at: '2026-12-15T08:00:00Z',
            who: 'owner',
            comment_kind: 'note',
            body: 'Mine',
            edited_at: '2026-12-15T09:00:00Z',
        },
        {
            kind: 'comment' as const,
            id: 'c-2',
            version: 1,
            mine: false,
            at: '2026-12-15T07:00:00Z',
            who: 'agent',
            comment_kind: 'note',
            body: 'Theirs',
        },
    ];
    it('O14_AC5 shows Edit on one own comment only, and says when it was edited', () => {
        const html = renderToStaticMarkup(
            <TaskView {...(base as unknown as ComponentProps<typeof TaskView>)} timeline={{ entries, more: false }} />,
        );
        expect(html.match(/aria-label="Edit this comment"/g)).toHaveLength(1);
        expect(html).toContain('edited 2026-12-15 09:00:00 UTC');
        expect(html).toContain('Theirs');
    });
});
