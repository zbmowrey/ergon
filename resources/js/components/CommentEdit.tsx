import { Form } from '@inertiajs/react';
import { useState } from 'react';

import { afterSave, type CommentDraft } from '../lib/comment-draft';
import { Refusal } from './TaskActions';

/** Editing one's own comment (W5-14, CM-2): the editor opens on the comment's words and version;
 * a stale edit says so, the page reloads and the text stays, so saving again replaces the new
 * words. The old words stay in the history below. */

const box = 'field';
const button = 'btn btn-primary';
const plain = 'btn';
const keep = { preserveScroll: true, preserveState: true };

export default function CommentEdit(p: { taskKey: string; id: string; version: number; body: string }) {
    const [draft, setDraft] = useState<CommentDraft | null>(null);
    const field = 'comment-edit-' + p.id;
    const errKey = 'comment_' + p.id;
    const staleKey = errKey + '_stale';
    // Capture the conflict response once. Later live refreshes need their own conflict.
    if (draft && draft.version === null) setDraft({ ...draft, version: p.version });
    if (!draft) {
        return (
            <button
                type="button"
                className={plain}
                aria-label="Edit this comment"
                onClick={() => {
                    setDraft({ body: p.body, version: p.version });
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
            onError={(errors) => {
                if (errors[staleKey]) setDraft((current) => current && { ...current, version: null });
            }}
            onSuccess={() => setDraft((current) => afterSave(current, draft, p.body))}
            className="flex flex-col gap-1"
        >
            {({ errors, processing }) => (
                <>
                    <label htmlFor={field} className="font-medium">
                        Edit comment
                    </label>
                    <input type="hidden" name="comment" value={p.id} />
                    <input type="hidden" name="version" value={draft.version ?? p.version} />
                    <textarea
                        id={field}
                        name="body"
                        rows={4}
                        required
                        value={draft.body}
                        aria-describedby={
                            (errors[staleKey] ?? errors[errKey] ?? errors.body ?? errors.version)
                                ? field + '-refused'
                                : undefined
                        }
                        onChange={(e) => setDraft({ ...draft, body: e.target.value })}
                        className={box}
                    />
                    {errors[staleKey] && draft.body !== p.body && <p className="text-muted">Now: {p.body}</p>}
                    <Refusal
                        id={field + '-refused'}
                        text={errors[staleKey] ?? errors[errKey] ?? errors.body ?? errors.version}
                    />
                    <div className="flex gap-2">
                        <button type="submit" disabled={processing} className={button}>
                            {processing ? 'Saving…' : 'Save'}
                        </button>
                        <button type="button" className={plain} onClick={() => setDraft(null)}>
                            Cancel
                        </button>
                    </div>
                </>
            )}
        </Form>
    );
}
