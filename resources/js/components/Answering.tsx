import { Form, router } from '@inertiajs/react';
import { type MouseEvent, useEffect, useRef, useState } from 'react';

import { passkeyProblem, signDecision } from '../lib/passkey';
import type { Question, Questions } from '../lib/questions';
import { Refusal } from './TaskActions';

export type { Question, QuestionOption, Questions } from '../lib/questions';

/** The owner's answers (W5-09; O-10, E5.5): workers' questions with an answer form and a way to
 * withdraw one, and accept or request changes on a task in review. Each form posts to the server,
 * which calls the catalogue operation and writes a refusal in words under the form's own key. */

/** Where a form goes back to: Waiting on me or the task's page. */
export type Back = 'waiting' | 'task';

const box = 'field';
const button = 'btn btn-primary';
const plain = 'btn';

interface ListProps {
    taskVersion?: number;
    questions: Questions;
    back: Back;
    showTask: boolean;
}

type Drafts = Map<string, { key: string; text: string }>;
type EditDraft = (question: Pick<Question, 'id' | 'key'>, text: string, submitted?: string) => void;

/** The questions, each with its answer form when open; the task each belongs to when showTask. The
 * list keeps the refusal of a form that went away because its question was closed elsewhere, and the
 * text typed in it, until a question's form is sent again. */
export function QuestionList(props: ListProps) {
    const [drafts, setDrafts] = useState<Drafts>(() => new Map());
    const edit: EditDraft = (q, text, submitted) => {
        setDrafts((previous) => {
            // Keep any newer typing while a submission was in flight.
            if (submitted !== undefined && previous.get(q.id)?.text !== submitted) return previous;
            const next = new Map(previous);
            if (text) next.set(q.id, { key: q.key, text });
            else next.delete(q.id);
            return next;
        });
    };
    const open = new Set(
        props.questions.problem ? [] : props.questions.items.filter((q) => q.state === 'open').map((q) => q.id),
    );
    const [lost, setLost] = useState<Lost>(nothingLost);
    const sent = useRef('');
    useEffect(() => {
        const offError = router.on('error', ({ detail }) => {
            const now = detail.page?.props.questions as Questions | undefined;
            const text = lostRefusal(detail.errors, now?.items ?? []);
            if (text) setLost({ text, typed: sent.current });
        });
        const offStart = router.on('start', ({ detail }) => {
            if (detail.visit.method === 'get' || !detail.visit.url.pathname.startsWith('/questions/')) return;
            // Answer drafts already survive a refusal. Only withdrawals need a second copy.
            sent.current = detail.visit.url.pathname.endsWith('/answer') ? '' : typedIn(detail.visit.data);
            setLost(nothingLost);
        });
        return () => {
            offError();
            offStart();
        };
    }, []);
    return (
        <>
            <LostAnswer {...lost} />
            {Array.from(drafts, ([id, { key, text }]) =>
                open.has(id) ? null : (
                    <div key={id} className="mb-3 flex flex-col gap-2 text-sm">
                        <label className="flex flex-col">
                            {key} is no longer open here. Copy your unsaved answer below.
                            <textarea readOnly rows={3} value={text} className={box} />
                        </label>
                        <button type="button" className={plain} onClick={() => edit({ id, key }, '')}>
                            Discard draft for {key}
                        </button>
                    </div>
                ),
            )}
            <Rows {...props} drafts={drafts} edit={edit} />
        </>
    );
}

/** A refusal whose form is gone, and the text that was typed in that form. */
interface Lost {
    text: string;
    typed: string;
}

const nothingLost: Lost = { text: '', typed: '' };

/** The text an answer or withdraw form was sent with, as typed; '' for any other form. */
export function typedIn(data: unknown): string {
    if (typeof data !== 'object' || data === null) return '';
    const { answer, note } = data as { answer?: unknown; note?: unknown };
    const typed = answer ?? note;
    return typeof typed === 'string' ? typed : '';
}

/** The kept refusal, and the typed text in a read-only box, so that it can be copied. */
export function LostAnswer({ text, typed }: Lost) {
    if (!text) return null;
    return (
        <div className="mb-3 flex flex-col gap-2 text-sm">
            <Refusal id="question-refused" text={text} />
            {typed && (
                <label htmlFor="question-refused-typed" className="flex flex-col">
                    What you typed (not saved; copy it from here)
                    <textarea id="question-refused-typed" readOnly rows={3} value={typed} className={box} />
                </label>
            )}
        </div>
    );
}

/** The words, with the question's key, of a refused answer or withdrawal whose question is not open
 * in the page that came back with the refusal; '' when the form is still there to show them. */
export function lostRefusal(errors: Record<string, unknown>, items: Question[]): string {
    for (const [name, text] of Object.entries(errors)) {
        const key = /^(?:answer|withdraw)_(.+)$/.exec(name)?.[1];
        if (key && !items.some((q) => q.key === key && q.state === 'open')) return `${key}: ${String(text)}`;
    }
    return '';
}

function Rows({
    questions,
    back,
    showTask,
    drafts,
    edit,
    taskVersion,
}: ListProps & { drafts: Drafts; edit: EditDraft }) {
    if (questions.problem) {
        return (
            <p
                role="alert"
                data-testid="questions-problem"
                className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
            >
                ⚠ {questions.problem}
            </p>
        );
    }
    if (questions.items.length === 0) {
        return (
            <p data-testid="questions-empty" className="text-sm text-muted">
                {back === 'waiting' ? 'No worker waits on an answer.' : 'No questions on this task.'}
            </p>
        );
    }
    return (
        <>
            <ul className="flex flex-col gap-3">
                {questions.items.map((q) => (
                    <QuestionCard
                        key={q.id}
                        question={q}
                        version={back === 'task' ? taskVersion : q.task.version}
                        draft={drafts.get(q.id)?.text ?? ''}
                        edit={edit}
                        back={back}
                        showTask={showTask}
                    />
                ))}
            </ul>
            {questions.more && <p className="mt-2 text-sm text-muted">More wait than this page shows.</p>}
        </>
    );
}

/** When a question was closed, to the minute, in UTC like the timeline. */
function At({ time }: { time: string | null }) {
    if (!time) return null;
    return (
        <span className="text-muted">
            {' '}
            · <time dateTime={time}>{time.slice(0, 16).replace('T', ' ')} UTC</time>
        </span>
    );
}

function QuestionCard({
    question: q,
    version,
    back,
    showTask,
    draft,
    edit,
}: {
    question: Question;
    version?: number;
    draft: string;
    edit: EditDraft;
    back: Back;
    showTask: boolean;
}) {
    const [reviewed, setReviewed] = useState(version);
    const changed = q.risky && reviewed !== version;
    const options = q.options ?? [];
    const answerId = `answer-${q.key}`;
    const errKey = `answer_${q.key}`;
    const [unsigned, setUnsigned] = useState('');
    const [signing, setSigning] = useState(false);
    // A risky question's form is signed first: the passkey's answer goes into its hidden field, then the
    // form is sent as any other.
    const sign = async (e: MouseEvent<HTMLButtonElement>) => {
        const form = e.currentTarget.form;
        if (!q.passkey || !form) return;
        e.preventDefault();
        if (!form.reportValidity()) return;
        const field = form.elements.namedItem('passkey');
        if (!(field instanceof HTMLInputElement)) return;
        field.value = '';
        setUnsigned('');
        setSigning(true);
        try {
            field.value = await signDecision(
                `/questions/${encodeURIComponent(q.key)}/passkey`,
                Object.fromEntries(new FormData(form)),
            );
            form.requestSubmit();
        } catch (err) {
            setUnsigned(passkeyProblem(err));
        } finally {
            setSigning(false);
        }
    };
    return (
        <li data-testid="question-row" className="panel p-3 text-sm">
            <p>
                <span className="key font-semibold">{q.key}</span>
                {showTask && (
                    <>
                        {' '}
                        on{' '}
                        <a href={`/t/${q.task.key}`} className="link key">
                            {q.task.key}
                        </a>{' '}
                        {q.task.title}
                    </>
                )}{' '}
                <span className="text-muted">
                    · asked by {q.asked_by}
                    {q.blocking ? ' · blocking' : ''}
                    {q.risky ? ' · risky' : ''} · {q.state}
                </span>
            </p>
            <pre className="words mt-2">{q.body}</pre>
            {q.recommendation && <p className="mt-1">Recommends: {q.recommendation}</p>}
            {q.state === 'answered' && (
                <p data-testid="answered" className="mt-1">
                    Answer{q.chosen_option ? ` (${q.chosen_option})` : ''} by {q.answered_by ?? 'the owner'}: {q.answer}
                    <At time={q.answered_at} />
                </p>
            )}
            {q.state === 'withdrawn' && (
                <p className="mt-1 text-muted">
                    Withdrawn: {q.withdrawn_note}
                    <At time={q.closed_at} />
                </p>
            )}
            {q.state === 'open' && (
                <Form
                    action={`/questions/${encodeURIComponent(q.key)}/answer`}
                    method="post"
                    onSuccess={() => edit(q, '', draft)}
                    options={{ preserveScroll: true }}
                    className="mt-2 flex flex-col gap-2"
                >
                    {({ errors, processing }) => (
                        <>
                            <input type="hidden" name="back" value={back} />
                            <input type="hidden" name="task" value={q.task.key} />
                            {q.risky && <input type="hidden" name="version" value={reviewed} />}
                            {changed && (
                                <p role="alert">
                                    Review the current brief before answering.{' '}
                                    <button type="button" className="link" onClick={() => setReviewed(version)}>
                                        I have read it
                                    </button>
                                </p>
                            )}
                            {q.passkey && <input type="hidden" name="passkey" />}
                            {options.length > 0 && (
                                <fieldset className="flex flex-col gap-1">
                                    <legend className="font-medium">Choose an option (optional)</legend>
                                    {options.map((o) => (
                                        <label key={o.key} className="flex items-start gap-2">
                                            <input type="radio" name="chosen_option" value={o.key} />
                                            <span>
                                                <strong>{o.key}</strong> {o.label}
                                                {o.detail && <span className="text-muted"> — {o.detail}</span>}
                                            </span>
                                        </label>
                                    ))}
                                </fieldset>
                            )}
                            <label htmlFor={answerId} className="flex flex-col">
                                Your answer
                                <textarea
                                    id={answerId}
                                    name="answer"
                                    value={draft}
                                    onChange={(e) => edit(q, e.target.value)}
                                    rows={3}
                                    required
                                    aria-invalid={errors[errKey] ? true : undefined}
                                    aria-describedby={
                                        unsigned || (errors[errKey] ?? errors.back) ? `${answerId}-error` : undefined
                                    }
                                    className={box}
                                />
                            </label>
                            <Refusal id={`${answerId}-error`} text={unsigned || (errors[errKey] ?? errors.back)} />
                            <div>
                                <button
                                    type="submit"
                                    disabled={processing || signing || changed}
                                    onClick={(e) => void sign(e)}
                                    className={button}
                                >
                                    Answer {q.key}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            )}
            {q.state === 'open' && <WithdrawForm questionKey={q.key} taskKey={q.task.key} back={back} />}
        </li>
    );
}

/** Take an open question back with a note that says why, behind a disclosure under its answer form. */
function WithdrawForm({ questionKey, taskKey, back }: { questionKey: string; taskKey: string; back: Back }) {
    const noteId = `withdraw-note-${questionKey}`;
    const errKey = `withdraw_${questionKey}`;
    return (
        <details className="mt-2" data-testid="withdraw">
            <summary className="link inline-block cursor-pointer leading-6">Withdraw {questionKey}…</summary>
            <Form
                action={`/questions/${encodeURIComponent(questionKey)}/withdraw`}
                method="post"
                resetOnSuccess
                options={{ preserveScroll: true }}
                className="mt-1 flex flex-col gap-2"
            >
                {({ errors, processing }) => (
                    <>
                        <input type="hidden" name="back" value={back} />
                        <input type="hidden" name="task" value={taskKey} />
                        <label htmlFor={noteId} className="flex flex-col">
                            Why it no longer needs an answer (required)
                            <textarea
                                id={noteId}
                                name="note"
                                rows={2}
                                required
                                aria-invalid={errors[errKey] ? true : undefined}
                                aria-describedby={(errors[errKey] ?? errors.back) ? `${noteId}-error` : undefined}
                                className={box}
                            />
                        </label>
                        <Refusal id={`${noteId}-error`} text={errors[errKey] ?? errors.back} />
                        <div>
                            <button type="submit" disabled={processing} className={plain}>
                                Withdraw {questionKey}
                            </button>
                        </div>
                    </>
                )}
            </Form>
        </details>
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
