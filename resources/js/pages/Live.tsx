import { Form, Head } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { useLive } from '../lib/live';

interface Task {
    id: string;
    key: string;
    title: string;
    created_at: string;
}

interface Props {
    tasks: number;
    task?: Task | null;
}

export default function Live({ tasks, task }: Props) {
    const { status, notLive, reloadLive } = useLive();
    const [updatedAt, setUpdatedAt] = useState(() => new Date());

    useEffect(() => setUpdatedAt(new Date()), [tasks, task?.id]);

    return (
        <>
            <Head title="Live" />

            <main className="mx-auto flex max-w-xl flex-col gap-6 p-8 text-[#1b1b18]">
                <header className="flex items-center justify-between">
                    <h1 className="text-lg font-medium">Live</h1>
                    <Form action="/logout" method="post">
                        <button type="submit" className="text-sm underline">
                            Log out
                        </button>
                    </Form>
                </header>

                <p data-testid="connection" className="text-sm">
                    {notLive ? (
                        <strong data-testid="not-live">
                            ⚠ Not live: changes show when you reload. Last update {updatedAt.toLocaleTimeString()}.
                        </strong>
                    ) : (
                        <span>Connection: {status}</span>
                    )}
                </p>

                <section>
                    <p className="text-sm text-[#706f6c]">Tasks</p>
                    <p data-testid="tasks" className="text-4xl font-semibold">
                        {tasks}
                    </p>
                </section>

                {task !== undefined && (
                    <section>
                        <p className="text-sm text-[#706f6c]">Task</p>
                        <p data-testid="task">
                            {task ? `${task.key} ${task.title} (${task.created_at})` : 'not filed yet'}
                        </p>
                    </section>
                )}

                <button
                    type="button"
                    data-testid="reload-live"
                    onClick={reloadLive}
                    className="self-start text-sm underline"
                >
                    Reload live values
                </button>
            </main>
        </>
    );
}
