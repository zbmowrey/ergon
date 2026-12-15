import { Form } from '@inertiajs/react';
import type { MouseEvent } from 'react';

import type { Question, Questions } from '../lib/questions';
import { Refusal } from './TaskActions';

export type { Question, QuestionOption, Questions } from '../lib/questions';

/** The owner's answers (W5-09; O-10, E5.5): workers' questions with an answer form, and accept or
 * request changes on a task in review. Each form posts to the server, which calls the catalogue
 * operation and writes a refusal in words under the form's own key. */

/** Where a form goes back to: Waiting on me or the task's page. */
export type Back = 'waiting' | 'task';

const box = 'rounded-md border border-edge bg-panel px-2 py-1 text-sm';
const button = 'rounded-md bg-accent px-3 py-1 text-sm font-medium text-accent-ink disabled:opacity-50';
const plain = 'rounded-md border border-edge px-3 py-1 text-sm disabled:opacity-50';

/** The questions, each with its answer form when open; the task each belongs to when showTask. */
export function QuestionList({ questions, back, showTask }: { questions: Questions; back: Back; showTask: boolean }) {
    if (questions.problem) {
        return (
            <p role="alert" data-testid="questions-problem" className="text-sm">
                ⚠ {questions.problem}
            </p>
        );
    }
    if (questions.items.length === 0) {
        return (
            <p data-testid="questions-empty" className="text-sm text-gray-600">
                {back === 'waiting' ? 'No worker waits on an answer.' : 'No questions on this task.'}
            </p>
        );
    }
    return (
        <>
            <ul className="flex flex-col gap-3">
                {questions.items.map((q) => (
                    <QuestionCard key={q.id} question={q} back={back} showTask={showTask} />
                ))}
            </ul>
            {questions.more && <p className="mt-2 text-sm text-gray-600">More wait than this page shows.</p>}
        </>
    );
}

export function QuestionCard({ question: q, back, showTask }: { question: Question; back: Back; showTask: boolean }) {
    const options = q.options ?? [];
    const answerId = `answer-${q.key}`;
    return (
        <li data-testid="question-row" className="rounded border border-gray-200 p-3 text-sm">
            <p>
                <span className="font-mono">{q.key}</span>
                {showTask && (
                    <>
                        {' '}
                        on{' '}
                        <a href={`/t/${q.task.key}`} className="font-mono underline">
                            {q.task.key}
                        </a>{' '}
                        {q.task.title}
                    </>
                )}{' '}
                <span className="text-gray-500">
                    · asked by {q.asked_by}
                    {q.blocking ? ' · blocking' : ''} · {q.state}
                </span>
            </p>
            <pre className="mt-1 whitespace-pre-wrap font-sans">{q.body}</pre>
            {q.recommendation && <p className="mt-1">Recommends: {q.recommendation}</p>}
            {q.state === 'answered' && (
                <p data-testid="answered" className="mt-1">
                    Answer{q.chosen_option ? ` (${q.chosen_option})` : ''} by {q.answered_by ?? 'the owner'}: {q.answer}
                </p>
            )}
            {q.state === 'withdrawn' && <p className="mt-1 text-gray-600">Withdrawn: {q.withdrawn_note}</p>}
            {q.state === 'open' && (
                <Form
                    action={`/questions/${encodeURIComponent(q.key)}/answer`}
                    method="post"
                    resetOnSuccess
                    options={{ preserveScroll: true }}
                    className="mt-2 flex flex-col gap-2"
                >
                    {({ errors, processing }) => (
                        <>
                            <input type="hidden" name="back" value={back} />
                            {options.length > 0 && (
                                <fieldset className="flex flex-col gap-1">
                                    <legend className="font-medium">Choose an option (optional)</legend>
                                    {options.map((o) => (
                                        <label key={o.key} className="flex items-start gap-2">
                                            <input type="radio" name="chosen_option" value={o.key} />
                                            <span>
                                                <strong>{o.key}</strong> {o.label}
                                                {o.detail && <span className="text-gray-600"> — {o.detail}</span>}
                                            </span>
                                        </label>
                                    ))}
                                </fieldset>
                            )}
                            <label htmlFor={answerId} className="flex flex-col">
                                Your answer
                                <textarea id={answerId} name="answer" rows={3} required className={box} />
                            </label>
                            <Refusal id={`${answerId}-error`} text={errors[`answer_${q.key}`] ?? errors.back} />
                            <div>
                                <button type="submit" disabled={processing} className={button}>
                                    Answer {q.key}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            )}
        </li>
    );
}

/** Accept the task's work, or send it back with a note (the note is required to send it back). */
export function ReviewForm({ taskKey, back }: { taskKey: string; back: Back }) {
    const noteId = `review-note-${taskKey}`;
    const choose = (decision: string) => (e: MouseEvent<HTMLButtonElement>) => {
        const field = e.currentTarget.form?.elements.namedItem('decision');
        if (field instanceof HTMLInputElement) field.value = decision;
    };
    return (
        <Form
            action={`/t/${encodeURIComponent(taskKey)}/review`}
            method="post"
            resetOnSuccess
            options={{ preserveScroll: true }}
            className="mt-2 flex flex-col gap-2 text-sm"
            data-testid="review-form"
        >
            {({ errors, processing }) => (
                <>
                    <input type="hidden" name="back" value={back} />
                    <input type="hidden" name="decision" defaultValue="accept" />
                    <label htmlFor={noteId} className="flex flex-col">
                        Note (required to request changes)
                        <textarea id={noteId} name="note" rows={2} className={box} />
                    </label>
                    <Refusal id={`${noteId}-error`} text={errors[`review_${taskKey}`] ?? errors.decision} />
                    <div className="flex flex-wrap gap-2">
                        <button type="submit" disabled={processing} onClick={choose('accept')} className={button}>
                            ✓ Accept {taskKey}
                        </button>
                        <button
                            type="submit"
                            disabled={processing}
                            onClick={choose('request_changes')}
                            className={plain}
                        >
                            ↩ Request changes on {taskKey}
                        </button>
                    </div>
                </>
            )}
        </Form>
    );
}
