import { Head } from '@inertiajs/react';
import { useEffect, useRef } from 'react';

import TaskScreen from '../components/TaskScreen';
import { closesOnEscape, closeTarget, keepLast } from '../lib/close';
import { useLive } from '../lib/live';
import type { TaskPageProps } from '../lib/task';

/** Back to the view the page was opened from (O-03 criterion 5). */
export function close(): void {
    if (closeTarget(document.referrer, window.location.origin, window.history.length) === 'back') window.history.back();
    else window.location.assign('/tasks');
}

export default function Task(next: TaskPageProps) {
    // A signal on the task's channel, the 30 s clock and a reconnect reload the whole page (W5-04).
    const live = useLive();
    const shown = useRef<TaskPageProps | null>(null);
    const shownAt = useRef(live.updatedAt);
    const { props, gone } = keepLast(shown.current, next);
    useEffect(() => {
        shown.current = props;
        if (!gone) shownAt.current = live.updatedAt;
    });
    useEffect(() => {
        const key = (e: KeyboardEvent) => {
            if (closesOnEscape(e.key, (e.target as HTMLElement | null)?.tagName ?? '')) close();
        };
        window.addEventListener('keydown', key);
        return () => window.removeEventListener('keydown', key);
    }, []);
    const title = props.task ? props.task.key + ' ' + props.task.title : 'No task ' + props.requested;
    return (
        <>
            <Head title={title} />
            <TaskScreen
                props={props}
                gone={gone}
                shownAt={gone ? shownAt.current : live.updatedAt}
                trouble={live.trouble}
                notLive={live.notLive}
                onRetry={live.retry}
                onClose={close}
            />
        </>
    );
}
