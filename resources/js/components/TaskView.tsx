import type { ReactNode } from 'react';

import { QuestionList, ReviewForm } from './Answering';
import AttemptsSection, { openAttempt } from './AttemptsSection';
import CommentEdit from './CommentEdit';
import TaskActions, { CommentBox } from './TaskActions';
import TaskEdits from './TaskEdits';

import type { Attachment, Attempt, Entry, LinkRow, Related, Relations, TaskFields, TaskPageProps } from '../lib/task';
import { CONTRACT, FACTS, changeWords, present, size, words } from '../lib/task';
import { holdWords } from '../lib/lease';

/** The task page's body (07#5): header, owner's words, contract, facts, relations, timeline,
 * attachments, and the Brief tab. Plain links, no Inertia, so it renders anywhere (tests too). */
export default function TaskView(props: TaskPageProps) {
    const { requested, task, missing, problems } = props;
    if (missing) return <Missing taskKey={requested} closest={missing.closest} />;
    return (
        <main className="mx-auto flex max-w-4xl flex-col gap-6 p-6 text-ink">
            <nav className="flex gap-4 text-sm">
                <a href="/tasks" className="underline">
                    All tasks
                </a>
                <a href="/new" className="underline">
                    New task
                </a>
            </nav>
            {problems.length > 0 && <Problems problems={problems} />}
            {task && <Body {...props} task={task} />}
        </main>
    );
}

function Missing({ taskKey, closest }: { taskKey: string; closest: string[] }) {
    return (
        <main className="mx-auto flex max-w-4xl flex-col gap-4 p-6 text-ink">
            <h1 className="text-lg font-medium">No task {taskKey}</h1>
            {closest.length > 0 && (
                <p className="text-sm">
                    Did you mean{' '}
                    {closest.map((k, i) => (
                        <span key={k}>
                            {i > 0 && ', '}
                            <a href={'/t/' + k} className="underline">
                                {k}
                            </a>
                        </span>
                    ))}
                    ?
                </p>
            )}
            <a href="/tasks" className="text-sm underline">
                Go to the task list
            </a>
        </main>
    );
}

function Problems({ problems }: { problems: string[] }) {
    return (
        <section role="alert" className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck">
            <p className="font-medium">⚠ Some of this task could not be read</p>
            <ul className="list-disc pl-5">
                {problems.map((p) => (
                    <li key={p}>{p}</li>
                ))}
            </ul>
        </section>
    );
}

function Body(props: TaskPageProps & { task: TaskFields }) {
    const { task, tab } = props;
    return (
        <>
            <Header task={task} attempts={props.attempts ?? []} />
            <TaskActions task={task} menu={props.menu ?? []} />
            {props.review && (
                <section aria-label="Review" className="flex flex-col gap-1 rounded-md border border-line p-3">
                    <h2 className="text-base font-medium">Review</h2>
                    <p className="text-sm">The work on this task waits for your review.</p>
                    <ReviewForm taskKey={task.key} back="task" />
                </section>
            )}
            {props.questions && (props.questions.items.length > 0 || props.questions.problem) && (
                <section aria-label="Questions" className="flex flex-col gap-2 rounded-md border border-line p-3">
                    <h2 className="text-base font-medium">Questions</h2>
                    <QuestionList questions={props.questions} back="task" showTask={false} />
                </section>
            )}
            <div role="tablist" aria-label="Task views" className="flex gap-4 border-b border-line text-sm">
                <Tab href={'/t/' + task.key} active={tab !== 'brief'} label="Task" />
                <Tab href={'/t/' + task.key + '?tab=brief'} active={tab === 'brief'} label="Brief" />
            </div>
            {tab === 'brief' ? <Brief text={props.brief ?? ''} /> : <Details {...props} />}
        </>
    );
}

function Tab({ href, active, label }: { href: string; active: boolean; label: string }) {
    return (
        <a
            role="tab"
            aria-selected={active}
            href={href}
            className={'-mb-px pb-2 ' + (active ? 'border-b-2 border-accent font-medium' : 'text-muted')}
        >
            {label}
            {active && <span className="sr-only"> (shown)</span>}
        </a>
    );
}

function Header({ task, attempts }: { task: TaskFields; attempts: Attempt[] }) {
    const held = openAttempt(attempts);
    const reason = present(task.status_reason) ? ' · ' + words(task.status_reason) : '';
    return (
        <header className="flex flex-col gap-1">
            <p className="text-sm text-muted">
                <span data-testid="task-key">{task.key}</span>
            </p>
            <h1 className="text-xl font-semibold">{task.title}</h1>
            <p className="text-sm" data-testid="task-status">
                Status: <strong>{task.status}</strong>
                {reason}
                {present(task.priority) && <> · Priority {words(task.priority)}</>}
                {present(task.lane) && <> · Lane {words(task.lane)}</>}
            </p>
            {held && (
                <p className="text-sm" data-testid="task-holder">
                    Held by {holdWords(held.holder, held.lease_state)}
                </p>
            )}
            {present(task.blocked_on) && <p className="text-sm">Blocked on: {words(task.blocked_on)}</p>}
            {present(task.status_note) && <p className="text-sm">Note: {words(task.status_note)}</p>}
        </header>
    );
}

function Details(props: TaskPageProps & { task: TaskFields }) {
    const { task } = props;
    const empty = [...CONTRACT, ...FACTS].filter(([f]) => !present(task[f])).map(([, label]) => label);
    return (
        <>
            <Section title="Owner's words">
                {present(task.owner_words) ? (
                    <pre className="whitespace-pre-wrap font-sans text-sm">{words(task.owner_words)}</pre>
                ) : (
                    <p className="text-sm text-muted">None recorded.</p>
                )}
                {present(task.description) && (
                    <>
                        <h3 className="mt-3 text-sm font-medium">Description</h3>
                        <pre className="whitespace-pre-wrap font-sans text-sm">{words(task.description)}</pre>
                    </>
                )}
            </Section>
            <Fields title="Work contract" task={task} fields={CONTRACT} multiline />
            <Fields title="Facts" task={task} fields={FACTS} />
            {present(task.custom) && (
                <Section title="Custom fields">
                    <pre className="whitespace-pre-wrap text-sm">{JSON.stringify(task.custom, null, 2)}</pre>
                </Section>
            )}
            {empty.length > 0 && <p className="text-sm text-muted">Empty fields: {empty.join(', ')}</p>}
            <RelationsSection relations={props.relations} />
            {props.editable && (
                <TaskEdits
                    task={task}
                    editable={props.editable}
                    linkKinds={props.link_kinds ?? []}
                    links={props.relations?.links ?? []}
                />
            )}
            <CommentBox taskKey={task.key} />
            <TimelineSection
                entries={props.timeline?.entries ?? []}
                more={props.timeline?.more ?? false}
                taskKey={task.key}
            />
            <AttachmentsSection attachments={props.attachments ?? []} />
            <AttemptsSection attempts={props.attempts ?? []} />
        </>
    );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
    return (
        <section aria-label={title} className="flex flex-col gap-2">
            <h2 className="text-base font-medium">{title}</h2>
            {children}
        </section>
    );
}

function Fields(p: { title: string; task: TaskFields; fields: [string, string][]; multiline?: boolean }) {
    const shown = p.fields.filter(([f]) => present(p.task[f]));
    if (shown.length === 0) return null;
    return (
        <Section title={p.title}>
            <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-1 text-sm">
                {shown.map(([f, label]) => (
                    <div key={f} className="contents">
                        <dt className="text-muted">{label}</dt>
                        <dd className={p.multiline ? 'whitespace-pre-wrap' : ''}>{words(p.task[f])}</dd>
                    </div>
                ))}
            </dl>
        </Section>
    );
}

function TaskLink({ t }: { t: Related }) {
    return (
        <>
            <a href={'/t/' + t.key} className="underline">
                {t.key}
            </a>{' '}
            {t.title} <span className="text-muted">({t.status})</span>
        </>
    );
}

function linkWords(l: LinkRow): string {
    return l.inbound ? l.kind + ' (from)' : l.kind;
}

function RelationsSection({ relations }: { relations?: Relations }) {
    const r = relations ?? { parents: [], children: [], links: [] };
    if (r.parents.length + r.children.length + r.links.length === 0) {
        return (
            <Section title="Relations">
                <p className="text-sm text-muted">No parent, children or links.</p>
            </Section>
        );
    }
    return (
        <Section title="Relations">
            <ul className="flex flex-col gap-1 text-sm">
                {r.parents.map((p, i) => (
                    <li key={'p' + p.key}>
                        {i === 0 ? 'Part of' : 'Within'} <TaskLink t={p} />
                    </li>
                ))}
                {r.children.map((c) => (
                    <li key={'c' + c.key}>
                        Child <TaskLink t={c} />
                    </li>
                ))}
                {r.links.map((l) => (
                    <li key={'l' + l.kind + l.other.key + String(l.inbound)}>
                        {linkWords(l)} <TaskLink t={l.other} />
                        {l.note && <span className="text-muted"> — {l.note}</span>}
                    </li>
                ))}
            </ul>
        </Section>
    );
}

function TimelineSection({ entries, more, taskKey }: { entries: Entry[]; more: boolean; taskKey: string }) {
    return (
        <Section title="Comments and history">
            {entries.length === 0 ? (
                <p className="text-sm text-muted">No comments or history yet.</p>
            ) : (
                <ol className="flex flex-col gap-3 text-sm">
                    {entries.map((e, i) => (
                        <li key={e.kind + e.at + String(i)} className="border-l-2 border-line pl-3">
                            {e.kind === 'comment' ? <CommentEntry e={e} taskKey={taskKey} /> : <EventEntry e={e} />}
                        </li>
                    ))}
                </ol>
            )}
            {more && <p className="text-sm text-muted">Older entries are not shown.</p>}
        </Section>
    );
}

function When({ e }: { e: Entry }) {
    return (
        <span className="text-muted">
            <time dateTime={e.at}>{e.at.replace('T', ' ').replace('Z', ' UTC')}</time> · {e.who}
        </span>
    );
}

function CommentEntry({ e, taskKey }: { e: Entry; taskKey: string }) {
    return (
        <>
            <p>
                <When e={e} /> · comment ({e.comment_kind})
                {e.edited_at && (
                    <span className="text-muted"> · edited {e.edited_at.replace('T', ' ').replace('Z', ' UTC')}</span>
                )}
            </p>
            <pre className="whitespace-pre-wrap font-sans">{e.body}</pre>
            {e.mine && e.id && <CommentEdit taskKey={taskKey} id={e.id} version={e.version ?? 1} body={e.body ?? ''} />}
        </>
    );
}

function EventEntry({ e }: { e: Entry }) {
    return (
        <>
            <p>
                <When e={e} /> · {e.action}
                {e.surface && <> on {e.surface}</>}
                {e.break_glass && <strong> · break-glass</strong>}
            </p>
            {e.from_status && e.to_status && (
                <p>
                    Status {e.from_status} → {e.to_status}
                </p>
            )}
            {(e.changes ?? []).length > 0 && (
                <ul className="pl-4">
                    {(e.changes ?? []).map((c) => (
                        <li key={c.field}>
                            {c.field}: {changeWords(c.before)} → {changeWords(c.after)}
                        </li>
                    ))}
                </ul>
            )}
            {e.reason && <p>Reason: {e.reason}</p>}
        </>
    );
}

function attachmentName(a: Attachment): string {
    return a.title ?? a.file_name ?? a.url ?? a.path ?? a.kind;
}

function AttachmentsSection({ attachments }: { attachments: Attachment[] }) {
    return (
        <Section title="Attachments">
            {attachments.length === 0 ? (
                <p className="text-sm text-muted">No attachments.</p>
            ) : (
                <ul className="flex flex-col gap-1 text-sm">
                    {attachments.map((a) => (
                        <li key={a.id}>
                            <span className="text-muted">[{a.role}]</span>{' '}
                            {a.url ? (
                                <a href={a.url} className="underline" rel="noreferrer noopener">
                                    {attachmentName(a)}
                                </a>
                            ) : (
                                attachmentName(a)
                            )}{' '}
                            <span className="text-muted">
                                {a.kind}
                                {a.size_bytes !== null && ' · ' + size(a.size_bytes)} · added by {a.added_by}
                            </span>
                        </li>
                    ))}
                </ul>
            )}
        </Section>
    );
}

function Brief({ text }: { text: string }) {
    return (
        <section aria-label="Brief" className="flex flex-col gap-2">
            <p className="text-sm text-muted">What a worker is told: task.bundle as the Markdown brief.</p>
            <pre data-testid="brief" className="overflow-x-auto rounded-md border border-line bg-panel p-4 text-sm">
                {text}
            </pre>
        </section>
    );
}
