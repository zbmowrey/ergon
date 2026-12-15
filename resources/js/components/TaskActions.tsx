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
};

export const RESOLUTIONS = [
    ['wont_do', "Won't do"],
    ['obsolete', 'Obsolete'],
    ['duplicate', 'Duplicate of…'],
    ['superseded', 'Superseded by…'],
];

const box = 'rounded-md border border-edge bg-panel px-2 py-1 text-sm';
const button = 'rounded-md bg-accent px-3 py-1 text-sm font-medium text-accent-ink disabled:opacity-50';
const plain = 'rounded-md border border-edge px-3 py-1 text-sm disabled:opacity-50';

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
        <section aria-label="Actions" className="flex flex-col gap-3 rounded-md border border-line p-3">
            <h2 className="text-base font-medium">Actions</h2>
            <StatusMenu taskKey={task.key} menu={menu} />
            <MoveButtons taskKey={task.key} version={typeof task.version === 'number' ? String(task.version) : ''} />
        </section>
    );
}

export function StatusMenu({ taskKey, menu }: { taskKey: string; menu: string[] }) {
    const [op, setOp] = useState(menu[0] ?? '');
    const [resolution, setResolution] = useState('wont_do');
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
                            value={op}
                            onChange={(e) => setOp(e.target.value)}
                            className={box}
                        >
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
                        <button type="submit" disabled={processing} className={button}>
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

export function CommentBox({ taskKey }: { taskKey: string }) {
    return (
        <Form
            action={'/t/' + taskKey + '/comments'}
            method="post"
            resetOnSuccess
            options={{ preserveScroll: true }}
            className="flex flex-col gap-2"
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
                </>
            )}
        </Form>
    );
}
