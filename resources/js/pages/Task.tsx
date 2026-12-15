import { Head } from '@inertiajs/react';

import NotLive from '../components/NotLive';
import TaskView from '../components/TaskView';
import { useLive } from '../lib/live';
import type { TaskPageProps } from '../lib/task';

export default function Task(props: TaskPageProps) {
    // A signal on the task's channel, the 30 s clock and a reconnect reload the whole page (W5-04).
    const live = useLive();
    const title = props.task ? props.task.key + ' ' + props.task.title : 'No task ' + props.requested;
    return (
        <>
            <Head title={title} />
            {live.notLive && <NotLive updatedAt={live.updatedAt} />}
            <TaskView {...props} />
        </>
    );
}
