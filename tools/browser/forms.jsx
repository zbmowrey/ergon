import { StatusMenu } from '../../resources/js/components/TaskActions';
import React from 'react';
import { createRoot } from 'react-dom/client';
import { flushSync } from 'react-dom';
import { router } from '@inertiajs/react';
import CommentEdit from '../../resources/js/components/CommentEdit';

import { QuestionList } from '../../resources/js/components/Answering';

const questions = [1, 2, 3].map((n) => ({
    id: String(n),
    key: 'Q-' + n,
    body: 'Which?',
    state: 'open',
    task: { key: 'ERG-1' },
}));
router.post = (url, data, opts) =>
    String(url).includes('/questions/')
        ? opts.onSuccess({})
        : opts.onError(
              data.body.length > 1000 ? { comment_demo: 'Body too long' } : { comment_demo_stale: 'Stale edit' },
          );
const root = createRoot(document.querySelector('main'));
window.update = (version) =>
    flushSync(() =>
        root.render(
            <>
                <QuestionList questions={{ items: version === 1 ? questions : [] }} showTask={false} back="waiting" />
                <StatusMenu
                    taskKey="ERG-1"
                    menu={version === 1 ? ['task.ready', 'task.drop'] : ['task.reopen', 'task.delete']}
                />
                <CommentEdit taskKey="ERG-1" id="demo" version={version} body={'Revision ' + version} />
            </>,
        ),
    );
window.update(1);
