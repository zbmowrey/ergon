import { Head } from '@inertiajs/react';

import TaskView from '../components/TaskView';
import type { TaskPageProps } from '../lib/task';

export default function Task(props: TaskPageProps) {
    const title = props.task ? props.task.key + ' ' + props.task.title : 'No task ' + props.requested;
    return (
        <>
            <Head title={title} />
            <TaskView {...props} />
        </>
    );
}
