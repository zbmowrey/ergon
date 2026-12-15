import { Link } from '@inertiajs/react';
import { type ReactNode, useState } from 'react';

import { ago } from '../lib/task-query';
import { QuestionList, type Questions, ReviewForm } from './Answering';
import type { TaskRow } from './TaskTable';

/** One list of the page: its rows, whether more wait than it shows, and a refusal's words. */
export interface Section {
    items: TaskRow[];
    more: boolean;
    problem: string;
}

/** Where a decision goes: the task's key, approved or declined, and the owner's note. */
export type Decide = (key: string, decision: 'approved' | 'declined', note: string) => void;

interface Props {
    approvals: Section;
    review: Section;
    questions: Questions;
    now: Date;
    onDecide: Decide;
    /** True while a decision is on its way, so the buttons wait. */
    busy?: boolean;
}

/** Waiting on me (07#3.3): approvals to decide, workers' questions to answer, tasks in review to accept or return. */
export default function WaitingLists({ approvals, review, questions, now, onDecide, busy = false }: Props) {
    return (
        <div className="flex flex-col gap-8">
            <section aria-labelledby="approvals-title">
                <h2 id="approvals-title" className="mb-2 font-semibold">
                    Approvals <span className="text-gray-500">({approvals.items.length})</span>
                </h2>
                <Body section={approvals} empty="No task waits for your approval.">
                    <ul className="flex flex-col gap-3">
                        {approvals.items.map((t) => (
                            <Approval key={t.id} task={t} now={now} onDecide={onDecide} busy={busy} />
                        ))}
                    </ul>
                </Body>
            </section>

            <section aria-labelledby="questions-title">
                <h2 id="questions-title" className="mb-2 font-semibold">
                    Questions <span className="text-gray-500">({questions.items.length})</span>
                </h2>
                <QuestionList questions={questions} back="waiting" showTask />
            </section>

            <section aria-labelledby="review-title">
                <h2 id="review-title" className="mb-2 font-semibold">
                    In review <span className="text-gray-500">({review.items.length})</span>
                </h2>
                <Body section={review} empty="Nothing is in review.">
                    <ul className="flex flex-col gap-3 text-sm">
                        {review.items.map((t) => (
                            <li key={t.id} data-testid="review-row" className="rounded border border-gray-200 p-3">
                                <Link href={`/t/${t.key}`} className="font-mono underline">
                                    {t.key}
                                </Link>{' '}
                                {t.title} <span className="text-gray-500">· {ago(t.status_changed_at, now)}</span>
                                <ReviewForm taskKey={t.key} back="waiting" />
                            </li>
                        ))}
                    </ul>
                </Body>
            </section>
        </div>
    );
}

/** A section's rows, or its refusal, or why it is empty, and a note when one page holds fewer than wait. */
function Body({ section, empty, children }: { section: Section; empty: string; children: ReactNode }) {
    if (section.problem) {
        return (
            <p role="alert" data-testid="problem" className="text-sm">
                ⚠ {section.problem}
            </p>
        );
    }
    if (section.items.length === 0) {
        return (
            <p data-testid="empty" className="text-sm text-gray-600">
                {empty}
            </p>
        );
    }
    return (
        <>
            {children}
            {section.more && <p className="mt-2 text-sm text-gray-600">More wait than this page shows.</p>}
        </>
    );
}

function Approval({ task, now, onDecide, busy }: { task: TaskRow; now: Date; onDecide: Decide; busy: boolean }) {
    const [note, setNote] = useState('');
    const noteId = `note-${task.id}`;
    return (
        <li data-testid="approval-row" className="rounded border border-gray-200 p-3">
            <p className="text-sm">
                <Link href={`/t/${task.key}`} className="font-mono underline">
                    {task.key}
                </Link>{' '}
                <span className="font-medium">{task.title}</span>{' '}
                <span className="text-gray-500">
                    · {task.priority} · waiting {ago(task.status_changed_at, now)}
                </span>
            </p>
            <div className="mt-2 flex flex-wrap items-end gap-2">
                <label htmlFor={noteId} className="flex flex-col text-sm">
                    Note (optional)
                    <input
                        id={noteId}
                        type="text"
                        value={note}
                        onChange={(e) => setNote(e.target.value)}
                        className="w-72 rounded border border-gray-300 px-2 py-1"
                    />
                </label>
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => onDecide(task.key, 'approved', note)}
                    className="rounded border border-gray-300 px-3 py-1 text-sm"
                >
                    ✓ Approve {task.key}
                </button>
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => onDecide(task.key, 'declined', note)}
                    className="rounded border border-gray-300 px-3 py-1 text-sm"
                >
                    ✗ Decline {task.key}
                </button>
            </div>
        </li>
    );
}
