import { Link } from '@inertiajs/react';
import { type ReactNode, useState } from 'react';

import { CONTRACT } from '../lib/task';
import { ago } from '../lib/task-query';
import { QuestionList, type Questions, ReviewForm } from './Answering';
import type { TaskRow } from './TaskTable';

/** One list of the page: its rows, whether more wait than it shows, and a refusal's words. */
export interface Section {
    items: TaskRow[];
    more: boolean;
    problem: string;
    /** True when a decision here needs the owner's passkey (02#11.1). */
    passkey?: boolean;
}

/** Where a decision goes: the task as shown, approved or declined, and the owner's note. */
export type Decide = (task: TaskRow, decision: 'approved' | 'declined', note: string) => void | Promise<void>;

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
                <h2 id="approvals-title" className="mb-2 flex items-center gap-2 font-semibold">
                    Approvals <Count n={approvals.items.length} />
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
                <h2 id="questions-title" className="mb-2 flex items-center gap-2 font-semibold">
                    Questions <Count n={questions.items.length} />
                </h2>
                <QuestionList questions={questions} back="waiting" showTask />
            </section>

            <section aria-labelledby="review-title">
                <h2 id="review-title" className="mb-2 flex items-center gap-2 font-semibold">
                    In review <Count n={review.items.length} />
                </h2>
                <Body section={review} empty="Nothing is in review.">
                    <ul className="flex flex-col gap-3 text-sm">
                        {review.items.map((t) => (
                            <li key={t.id} data-testid="review-row" className="panel p-3">
                                <Link href={`/t/${t.key}`} className="link key">
                                    {t.key}
                                </Link>{' '}
                                {t.title} <span className="text-muted">· {ago(t.status_changed_at, now)}</span>
                                <ReviewForm taskKey={t.key} back="waiting" />
                            </li>
                        ))}
                    </ul>
                </Body>
            </section>
        </div>
    );
}

/** How many wait in a section: a pill, tinted when any do; the number says it too (V-6). */
function Count({ n }: { n: number }) {
    return <span className={n > 0 ? 'pill pill-wait' : 'pill'}>{n}</span>;
}

/** A section's rows, or its refusal, or why it is empty, and a note when one page holds fewer than wait. */
function Body({ section, empty, children }: { section: Section; empty: string; children: ReactNode }) {
    if (section.problem) {
        return (
            <p
                role="alert"
                data-testid="problem"
                className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
            >
                ⚠ {section.problem}
            </p>
        );
    }
    if (section.items.length === 0) {
        return (
            <p data-testid="empty" className="text-sm text-muted">
                {empty}
            </p>
        );
    }
    return (
        <>
            {children}
            {section.more && <p className="mt-2 text-sm text-muted">More wait than this page shows.</p>}
        </>
    );
}

const BRIEF = [
    ['owner_words', "Owner's words"],
    ...CONTRACT,
    ['repo', 'Repo'],
    ['risk', 'Risk'],
    ['parent_id', 'Parent task (its text is not part of this approval)'],
    ['source_url', 'Source address'],
];

/** What the owner is about to approve with a passkey, in full, and a warning when it changed under the reader. */
function Brief({ brief }: { brief: Record<string, string> }) {
    const text = JSON.stringify(brief);
    const [read, setRead] = useState(text);
    return (
        <>
            {read !== text && (
                <p role="alert" className="mt-2 rounded-md border border-stuck-line bg-stuck-bg p-2 text-sm text-stuck">
                    ⚠ This task changed after you opened the page. Read it again.{' '}
                    <button type="button" className="link" onClick={() => setRead(text)}>
                        I have read it
                    </button>
                </p>
            )}
            <dl data-testid="brief" className="mt-2 grid gap-1 text-sm">
                {BRIEF.filter(([name]) => brief[name]).map(([name, label]) => (
                    <div key={name}>
                        <dt className="text-muted">{label}</dt>
                        <dd className="break-words whitespace-pre-wrap">{brief[name]}</dd>
                    </div>
                ))}
            </dl>
        </>
    );
}

function Approval({ task, now, onDecide, busy }: { task: TaskRow; now: Date; onDecide: Decide; busy: boolean }) {
    const [note, setNote] = useState('');
    const noteId = `note-${task.id}`;
    return (
        <li data-testid="approval-row" className="panel p-3">
            <p className="text-sm">
                <Link href={`/t/${task.key}`} className="link key">
                    {task.key}
                </Link>{' '}
                <span className="font-medium">{task.title}</span>{' '}
                <span className="text-muted">
                    · {task.priority} · waiting {ago(task.status_changed_at, now)}
                </span>
            </p>
            {task.brief && <Brief brief={task.brief} />}
            <div className="mt-2 flex flex-wrap items-end gap-2">
                <label htmlFor={noteId} className="flex flex-col text-sm">
                    Note (optional)
                    <input
                        id={noteId}
                        type="text"
                        value={note}
                        onChange={(e) => setNote(e.target.value)}
                        className="field w-72 max-w-full"
                    />
                </label>
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => void onDecide(task, 'approved', note)}
                    className="btn btn-primary"
                >
                    ✓ Approve {task.key}
                </button>
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => void onDecide(task, 'declined', note)}
                    className="btn btn-danger"
                >
                    ✗ Decline {task.key}
                </button>
            </div>
        </li>
    );
}
