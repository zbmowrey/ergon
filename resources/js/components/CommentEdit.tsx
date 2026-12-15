import { Form } from '@inertiajs/react';
import { useState } from 'react';

import { Refusal } from './TaskActions';
import { sentVersion } from './TaskEdits';

/** Editing one's own comment (W5-14, CM-2): the editor opens on the comment's words and version;
 * a stale edit says so, the page reloads and the text stays, so saving again replaces the new
 * words. The old words stay in the history below. */

const box = 'rounded-md border border-edge bg-panel px-2 py-1 text-sm';
const button = 'rounded-md bg-accent px-3 py-1 text-sm font-medium text-accent-ink disabled:opacity-50';
const plain = 'rounded-md border border-edge px-3 py-1 text-sm disabled:opacity-50';
const keep = { preserveScroll: true, preserveState: true };

export default function CommentEdit(p: { taskKey: string; id: string; version: number; body: string }) {
    const [open, setOpen] = useState(false);
    const [value, setValue] = useState(p.body);
    const [opened, setOpened] = useState('');
    const version = String(p.version);
    const field = 'comment-edit-' + p.id;
    const errKey = 'comment_' + p.id;
    if (!open) {
        return (
            <button
                type="button"
                className={plain}
                aria-label="Edit this comment"
                onClick={() => {
                    setValue(p.body);
                    setOpened(version);
                    setOpen(true);
                }}
            >
                Edit
            </button>
        );
    }
    return (
        <Form
            action={'/t/' + p.taskKey + '/comments/edit'}
            method="post"
            options={keep}
            onSuccess={() => setOpen(false)}
            className="flex flex-col gap-1"
        >
            {({ errors, processing }) => (
                <>
                    <label htmlFor={field} className="font-medium">
                        Edit comment
                    </label>
                    <input type="hidden" name="comment" value={p.id} />
                    <input
                        type="hidden"
                        name="version"
                        value={sentVersion(opened, version, Boolean(errors[errKey] ?? errors.version))}
                    />
                    <textarea
                        id={field}
                        name="body"
                        rows={4}
                        required
                        value={value}
                        aria-describedby={errors[errKey] ? field + '-refused' : undefined}
                        onChange={(e) => setValue(e.target.value)}
                        className={box}
                    />
                    {errors[errKey] && value !== p.body && <p className="text-muted">Now: {p.body}</p>}
                    <Refusal id={field + '-refused'} text={errors[errKey] ?? errors.body} />
                    <div className="flex gap-2">
                        <button type="submit" disabled={processing} className={button}>
                            {processing ? 'Saving…' : 'Save'}
                        </button>
                        <button type="button" className={plain} onClick={() => setOpen(false)}>
                            Cancel
                        </button>
                    </div>
                </>
            )}
        </Form>
    );
}
