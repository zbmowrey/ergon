import { Form, Head } from '@inertiajs/react';

import { Refusal } from '../components/TaskActions';
import TopBar from '../components/TopBar';

const box = 'field px-3 py-2 text-base';

/** New task (W5-05, O-14 core): a title, the owner's words and a description. The task is
 * filed in the inbox and its page opens, where the status menu readies it; a refusal is shown in words. */
export default function NewTask() {
    return (
        <>
            <Head title="New task" />
            <TopBar current="/new" />
            <main className="panel mx-auto mt-6 flex max-w-2xl flex-col gap-4 p-6 text-ink">
                <h1 className="text-xl font-semibold">New task</h1>
                <Form action="/tasks" method="post" className="flex flex-col gap-3">
                    {({ errors, processing }) => (
                        <>
                            <Refusal id="create-refused" text={errors.form} />
                            <label htmlFor="title" className="text-sm font-medium">
                                Title
                            </label>
                            <input
                                id="title"
                                name="title"
                                required
                                autoFocus
                                aria-invalid={errors.title ? true : undefined}
                                className={box}
                            />
                            {errors.title && <p className="text-sm text-stuck">{errors.title}</p>}
                            <label htmlFor="owner_words" className="text-sm font-medium">
                                Your words (what you want, as you would say it)
                            </label>
                            <textarea id="owner_words" name="owner_words" rows={4} className={box} />
                            <label htmlFor="description" className="text-sm font-medium">
                                Description (optional)
                            </label>
                            <textarea id="description" name="description" rows={4} className={box} />
                            <div>
                                <button
                                    type="submit"
                                    disabled={processing}
                                    className="btn btn-primary px-4 py-2 text-base"
                                >
                                    {processing ? 'Filing…' : 'File the task'}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            </main>
        </>
    );
}
