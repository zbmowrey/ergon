import { Form } from '@inertiajs/react';

import type { Attempt } from '../lib/task';
import { Refusal } from './TaskActions';
import { openAttempt } from './AttemptsSection';

/** Take a claimed task back from its holder (W6-10, O-17): Release sends it back to ready for any
 * worker; Stop blocks it until the owner changes it. Both need a reason (BG-1). The former holder's
 * next call is refused with the owner's words by the core. */
export default function TakeBack({
    taskKey,
    status,
    attempts,
}: {
    taskKey: string;
    status: string;
    attempts: Attempt[];
}) {
    const held = status === 'claimed' || status === 'in_progress';
    const open = openAttempt(attempts);
    if (!held || !open) return null;
    return (
        <section aria-label="Take back" className="panel flex flex-col gap-2 p-4">
            <h2 className="heading">Take back</h2>
            <p className="text-sm">
                {taskKey} is held by <strong>{open.holder}</strong>. Releasing or stopping ends their claim: their next
                call is refused and says the owner took the task back.
            </p>
            <Form action={'/t/' + taskKey + '/takeback'} method="post" resetOnSuccess className="flex flex-col gap-2">
                {({ errors, processing }) => (
                    <>
                        <label htmlFor="takeback-reason" className="text-sm">
                            Reason (required)
                        </label>
                        <textarea
                            id="takeback-reason"
                            name="reason"
                            rows={2}
                            required
                            aria-describedby={errors.takeback ? 'takeback-refused' : undefined}
                            className="field"
                        />
                        <Refusal id="takeback-refused" text={errors.takeback ?? errors.action} />
                        <div className="flex flex-wrap gap-2">
                            <button type="submit" name="action" value="release" disabled={processing} className="btn">
                                Release: back to ready
                            </button>
                            <button
                                type="submit"
                                name="action"
                                value="stop"
                                disabled={processing}
                                className="btn btn-primary"
                            >
                                Stop: block for me
                            </button>
                        </div>
                    </>
                )}
            </Form>
        </section>
    );
}
