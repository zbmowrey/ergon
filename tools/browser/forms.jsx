import { StatusMenu } from '../../resources/js/components/TaskActions';
import React from 'react';
import { createRoot } from 'react-dom/client';
import { flushSync } from 'react-dom';
import { router } from '@inertiajs/react';
import CommentEdit from '../../resources/js/components/CommentEdit';

router.post = (_url, data, opts) =>
    opts.onError(data.body.length > 1000 ? { comment_demo: 'Body too long' } : { comment_demo_stale: 'Stale edit' });
const root = createRoot(document.querySelector('main'));
window.update = (version) =>
    flushSync(() =>
        root.render(
            <>
                <StatusMenu
                    taskKey="ERG-1"
                    menu={version === 1 ? ['task.ready', 'task.drop'] : ['task.reopen', 'task.delete']}
                />
                <CommentEdit taskKey="ERG-1" id="demo" version={version} body={'Revision ' + version} />
            </>,
        ),
    );
window.update(1);
