import { Form } from '@inertiajs/react';
import { useState } from 'react';

import type { TaskFields } from '../lib/task';

/** The task page's actions (W5-05): the status menu with a reason, move up or down, and the
 * comment box. The server derives the menu and writes every refusal in words. */

/** Each status operation's label and whether it needs a reason (task.block, close and drop do). */
export const OPS: Record<string, { label: string; reason: boolean }> = {
    'task.ready': { label: 'Ready', reason: false },
    'task.unready': { label: 'Back to inbox (unready)', reason: false },
    'task.block': { label: 'Block', reason: true },
    'task.unblock': { label: 'Unblock', reason: false },
    'task.close': { label: 'Close as done', reason: true },
    'task.drop': { label: 'Drop', reason: true },
    'task.reopen': { label: 'Reopen', reason: false },
    'task.delete': { label: 'Delete (hide from every list)', reason: true },
    'task.restore': { label: 'Restore', reason: false },
};

export const RESOLUTIONS = [
    ['wont_do', "Won't do"],
    ['obsolete', 'Obsolete'],
    ['duplicate', 'Duplicate of…'],
    ['superseded', 'Superseded by…'],
];

const box = 'field';
const button = 'btn btn-primary';
const plain = 'btn';

export function Refusal({ id, text }: { id: string; text?: string }) {
    if (!text) return null;
    return (
        <p id={id} role="alert" className="rounded-md border border-stuck-line bg-stuck-bg p-2 text-sm text-stuck">
            ⚠ {text}
        </p>
    );
}

export default function TaskActions({ task, menu }: { task: TaskFields; menu: string[] }) {
    return (
        <section aria-label="Actions" className="panel flex flex-col gap-3 p-4">
            <h2 className="heading">Actions</h2>
            {typeof task.deleted_at === 'string' && (
                <p role="status" className="text-sm text-muted">
                    Deleted: hidden from every list, board and count. Restore brings it back as it was.
                </p>
            )}
            <StatusMenu taskKey={task.key} menu={menu} />
            <MoveButtons taskKey={task.key} version={typeof task.version === 'number' ? String(task.version) : ''} />
        </section>
    );
}

export function StatusMenu({ taskKey, menu }: { taskKey: string; menu: string[] }) {
    const [op, setOp] = useState(menu[0] ?? '');
    const [resolution, setResolution] = useState('wont_do');
    // A select with no matching option would silently submit its first entry.
    if (op && !menu.includes(op)) setOp('');
    if (menu.length === 0) return <p className="text-sm text-muted">No change of status is open from here.</p>;
    const needs = OPS[op]?.reason ?? false;
    return (
        <Form action={'/t/' + taskKey + '/status'} method="post" resetOnSuccess className="flex flex-col gap-2">
            {({ errors, processing }) => (
                <>
                    <div className="flex flex-wrap items-center gap-2">
                        <label htmlFor="status-op" className="text-sm font-medium">
                            Change status
                        </label>
                        <select
                            id="status-op"
                            name="op"
                            required
                            value={op}
                            onChange={(e) => setOp(e.target.value)}
                            className={box}
                        >
                            {!op && (
                                <option value="" disabled>
                                    Options changed. Choose a status
                                </option>
                            )}
                            {menu.map((o) => (
                                <option key={o} value={o}>
                                    {OPS[o]?.label ?? o}
                                </option>
                            ))}
                        </select>
                    </div>
                    {op === 'task.block' && (
                        <input
                            name="blocked_on"
                            aria-label="Blocked on"
                            placeholder="Blocked on (optional)"
                            className={box}
                        />
                    )}
                    {op === 'task.drop' && (
                        <div className="flex flex-wrap gap-2">
                            <select
                                name="resolution"
                                aria-label="Resolution"
                                value={resolution}
                                onChange={(e) => setResolution(e.target.value)}
                                className={box}
                            >
                                {RESOLUTIONS.map(([v, l]) => (
                                    <option key={v} value={v}>
                                        {l}
                                    </option>
                                ))}
                            </select>
                            {(resolution === 'duplicate' || resolution === 'superseded') && (
                                <input
                                    name="other_task"
                                    aria-label="Other task"
                                    placeholder="Other task, e.g. ERG-12"
                                    className={box}
                                />
                            )}
                        </div>
                    )}
                    {op === 'task.reopen' && (
                        <label className="flex items-center gap-2 text-sm">
                            <input type="checkbox" name="ready" value="1" /> Go on to ready if it can
                        </label>
                    )}
                    <label htmlFor="status-reason" className="text-sm">
                        Reason{needs ? ' (required)' : ' (optional)'}
                    </label>
                    <textarea
                        id="status-reason"
                        name="reason"
                        rows={2}
                        required={needs}
                        aria-describedby={errors.status ? 'status-refused' : undefined}
                        className={box}
                    />
                    <Refusal id="status-refused" text={errors.status ?? errors.op} />
                    <div>
                        <button type="submit" disabled={processing || !op} className={button}>
                            {processing ? 'Saving…' : 'Apply'}
                        </button>
                    </div>
                </>
            )}
        </Form>
    );
}

export function MoveButtons({ taskKey, version }: { taskKey: string; version: string }) {
    return (
        <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-start gap-2">
                <span className="text-sm font-medium">Order</span>
                {(['up', 'down'] as const).map((d) => (
                    <Form key={d} action={'/t/' + taskKey + '/move'} method="post" options={{ preserveScroll: true }}>
                        {({ errors, processing }) => (
                            <>
                                <input type="hidden" name="direction" value={d} />
                                <input type="hidden" name="version" value={version} />
                                <button type="submit" disabled={processing} className={plain}>
                                    {d === 'up' ? '↑ Move up' : '↓ Move down'}
                                </button>
                                <Refusal id={'move-refused-' + d} text={errors.move ?? errors.direction} />
                            </>
                        )}
                    </Form>
                ))}
            </div>
        </div>
    );
}

/** What the comment box says when a post did not reach the server; the text stays in the box (O-14 criterion 3). */
export function postFailure(kind: 'unreachable' | 'server'): string {
    return kind === 'unreachable'
        ? 'Not posted: the connection was lost. Your text is kept here; post again when Ergon is back.'
        : 'Not posted: Ergon answered with an error. Your text is kept here; try again.';
}

/** The post's failure callbacks: say it in words and keep Inertia's error page away, so the box and its text stay. */
export function postHandlers(set: (why: string) => void) {
    return {
        onStart: () => set(''),
        onNetworkError: () => {
            set(postFailure('unreachable'));
            return false;
        },
        onHttpException: () => {
            set(postFailure('server'));
            return false;
        },
    };
}

export function CommentBox({ taskKey }: { taskKey: string }) {
    const [lost, setLost] = useState('');
    return (
        <Form
            action={'/t/' + taskKey + '/comments'}
            method="post"
            resetOnSuccess
            options={{ preserveScroll: true, ...postHandlers(setLost) }}
            className="panel flex flex-col gap-2 p-4"
        >
            {({ errors, processing }) => (
                <>
                    <label htmlFor="comment-body" className="text-sm font-medium">
                        Add a comment
                    </label>
                    <textarea id="comment-body" name="body" rows={3} required className={box} />
                    <div className="flex items-center gap-2">
                        <label htmlFor="comment-kind" className="text-sm">
                            Kind
                        </label>
                        <select id="comment-kind" name="kind" className={box} defaultValue="note">
                            {['note', 'decision', 'tried', 'failed', 'worked', 'learned', 'next'].map((k) => (
                                <option key={k} value={k}>
                                    {k}
                                </option>
                            ))}
                        </select>
                        <button type="submit" disabled={processing} className={button}>
                            {processing ? 'Adding…' : 'Comment'}
                        </button>
                    </div>
                    <Refusal id="comment-refused" text={errors.comment ?? errors.body} />
                    <Refusal id="comment-lost" text={lost} />
                </>
            )}
        </Form>
    );
}
