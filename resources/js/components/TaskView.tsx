import type { ReactNode } from 'react';

import { QuestionList, ReviewForm } from './Answering';
import AttemptsSection, { openAttempt } from './AttemptsSection';
import CommentEdit from './CommentEdit';
import FlagMarks from './FlagMarks';
import type { Flag } from '../lib/flags';
import TaskActions, { CommentBox } from './TaskActions';
import TakeBack from './TakeBack';
import TaskEdits from './TaskEdits';
import TopBar from './TopBar';

import type { Attachment, Attempt, Entry, LinkRow, Related, Relations, TaskFields, TaskPageProps } from '../lib/task';
import { CONTRACT, FACTS, changeWords, fieldWords, present, size, words } from '../lib/task';
import { isLong, statusStays, textChange } from '../lib/history';
import { holdWords } from '../lib/lease';

/** The task page's body (07#5): header, owner's words, contract, facts, relations, timeline,
 * attachments, and the Brief tab. Plain links, no Inertia, so it renders anywhere (tests too). */
export default function TaskView(props: TaskPageProps & { onClose?: () => void }) {
    const { requested, task, missing, problems, onClose } = props;
    if (missing) return <Missing taskKey={requested} closest={missing.closest} />;
    return (
        <>
            <TopBar />
            <main className="mx-auto flex max-w-4xl flex-col gap-4 p-4 text-ink">
                <CloseLink onClose={onClose} />
                {problems.length > 0 && <Problems problems={problems} />}
                {task && <Body {...props} task={task} />}
            </main>
        </>
    );
}

/** Close: back to the view as it was left (O-03 criterion 5); Escape does the same. Without a
 * handler (a test, no script) it is a plain link to the List. */
export function CloseLink({ onClose }: { onClose?: () => void }) {
    return (
        <a
            href="/tasks"
            data-testid="close"
            aria-keyshortcuts="Escape"
            className="btn btn-small self-end"
            onClick={(e) => {
                if (onClose) {
                    e.preventDefault();
                    onClose();
                }
            }}
        >
            Close <span className="text-xs text-muted">(Esc)</span>
        </a>
    );
}

function Missing({ taskKey, closest }: { taskKey: string; closest: string[] }) {
    return (
        <>
            <TopBar />
            <main className="panel mx-auto mt-8 flex max-w-xl flex-col gap-3 p-6 text-ink">
                <h1 className="text-xl font-semibold">No task {taskKey}</h1>
                {closest.length > 0 && (
                    <p className="text-sm">
                        Did you mean{' '}
                        {closest.map((k, i) => (
                            <span key={k}>
                                {i > 0 && ', '}
                                <a href={'/t/' + k} className="link key">
                                    {k}
                                </a>
                            </span>
                        ))}
                        ?
                    </p>
                )}
                <a href="/tasks" className="btn self-start">
                    Go to the task list
                </a>
            </main>
        </>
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
            <TakeBack taskKey={task.key} status={task.status} attempts={props.attempts ?? []} />
            {props.review && (
                <section aria-label="Review" className="panel flex flex-col gap-1 border-wait-line p-4">
                    <h2 className="heading">Review</h2>
                    <p className="text-sm">The work on this task waits for your review.</p>
                    <ReviewForm taskKey={task.key} back="task" />
                </section>
            )}
            {props.questions && (props.questions.items.length > 0 || props.questions.problem) && (
                <section aria-label="Questions" className="panel flex flex-col gap-2 border-wait-line p-4">
                    <h2 className="heading">Questions</h2>
                    <QuestionList
                        questions={props.questions}
                        back="task"
                        taskVersion={typeof task.version === 'number' ? task.version : undefined}
                        showTask={false}
                    />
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
            className={
                '-mb-px px-1 pb-2 ' + (active ? 'border-b-2 border-accent font-medium' : 'text-muted hover:text-ink')
            }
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
            <p className="key text-muted">
                <span data-testid="task-key">{task.key}</span>
            </p>
            <h1 className="text-2xl leading-tight font-semibold">{task.title}</h1>
            <p className={'text-sm st-' + words(task.status)} data-testid="task-status">
                <i aria-hidden="true" className="st-dot mr-1.5" />
                Status: <strong>{task.status}</strong>
                {reason}
                {present(task.priority) && <> · Priority {words(task.priority)}</>}
                {present(task.lane) && <> · Lane {words(task.lane)}</>}
            </p>
            <FlagMarks flags={task.flags as Flag[] | undefined} detail />
            {held && (
                <p className={'text-sm ls-' + (held.lease_state ?? 'none')} data-testid="task-holder">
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
                    <pre className="words">{words(task.owner_words)}</pre>
                ) : (
                    <p className="text-sm text-muted">None recorded.</p>
                )}
                {present(task.description) && (
                    <>
                        <h3 className="heading mt-2">Description</h3>
                        <pre className="whitespace-pre-wrap font-sans text-sm">{words(task.description)}</pre>
                    </>
                )}
            </Section>
            <Fields title="Work contract" task={task} fields={CONTRACT} multiline />
            <Fields title="Facts" task={task} fields={FACTS} zone={props.zone} />
            {present(task.custom) && task.custom !== '{}' && (
                <Section title="Custom fields">
                    <pre className="whitespace-pre-wrap text-sm">{JSON.stringify(task.custom, null, 2)}</pre>
                </Section>
            )}
            {empty.length > 0 && <p className="px-1 text-xs text-muted">Empty fields: {empty.join(', ')}</p>}
            <RelationsSection relations={props.relations} />
            {props.editable && (
                <TaskEdits
                    task={task}
                    editable={props.editable}
                    linkKinds={props.link_kinds ?? []}
                    links={props.relations?.links ?? []}
                    zone={props.zone}
                />
            )}
            <CommentBox taskKey={task.key} />
            <TimelineSection
                entries={props.timeline?.entries ?? []}
                more={props.timeline?.more ?? false}
                taskKey={task.key}
                createdAt={typeof task.created_at === 'string' ? task.created_at : null}
            />
            <AttachmentsSection attachments={props.attachments ?? []} />
            <AttemptsSection attempts={props.attempts ?? []} />
        </>
    );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
    return (
        <section aria-label={title} className="panel flex flex-col gap-2 p-4">
            <h2 className="heading">{title}</h2>
            {children}
        </section>
    );
}

function Fields(p: { title: string; task: TaskFields; fields: typeof FACTS; multiline?: boolean; zone?: string }) {
    const shown = p.fields.filter(([f]) => present(p.task[f]));
    if (shown.length === 0) return null;
    return (
        <Section title={p.title}>
            <dl className="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[max-content_1fr]">
                {shown.map(([f, label]) => (
                    <div key={f} className="contents">
                        <dt className="text-muted">{label}</dt>
                        <dd className={p.multiline ? 'whitespace-pre-wrap' : ''}>
                            {fieldWords(f, p.task[f], p.zone ?? 'UTC')}
                        </dd>
                    </div>
                ))}
            </dl>
        </Section>
    );
}

function TaskLink({ t }: { t: Related }) {
    return (
        <>
            <a href={'/t/' + t.key} className="link key">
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

function TimelineSection(p: { entries: Entry[]; more: boolean; taskKey: string; createdAt?: string | null }) {
    const { entries, more, taskKey } = p;
    const stays = statusStays(entries, p.createdAt ?? null, !more);
    return (
        <Section title="Comments and history">
            {entries.length === 0 ? (
                <p className="text-sm text-muted">No comments or history yet.</p>
            ) : (
                <ol className="tl flex flex-col gap-3 text-sm">
                    {entries.map((e, i) => (
                        <li key={e.kind + e.at + String(i)}>
                            {e.kind === 'comment' ? (
                                <CommentEntry e={e} taskKey={taskKey} />
                            ) : (
                                <EventEntry e={e} stay={stays.get(i)} />
                            )}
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
        <span className="text-xs text-muted">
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
            <pre className="mt-0.5 font-sans whitespace-pre-wrap">{e.body}</pre>
            {e.mine && e.id && <CommentEdit taskKey={taskKey} id={e.id} version={e.version ?? 1} body={e.body ?? ''} />}
        </>
    );
}

function EventEntry({ e, stay }: { e: Entry; stay?: string }) {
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
                    {stay && (
                        <span className="text-muted">
                            {' '}
                            · after {stay} in {e.from_status}
                        </span>
                    )}
                </p>
            )}
            <Changes changes={e.changes ?? []} />
            {e.reason && <p>Reason: {e.reason}</p>}
        </>
    );
}

/** An event's field changes; a long list (a task's creation) is folded so the timeline stays readable. */
function Changes({ changes }: { changes: NonNullable<Entry['changes']> }) {
    if (changes.length === 0) return null;
    const list = (
        <ul className="text-xs text-ink2">
            {changes.map((c) => (
                <li key={c.field}>
                    {isLong(c.before) || isLong(c.after) ? (
                        <TextDiff field={c.field} before={c.before} after={c.after} />
                    ) : (
                        <>
                            {c.field}: {changeWords(c.before)} → {changeWords(c.after)}
                        </>
                    )}
                </li>
            ))}
        </ul>
    );
    if (changes.length <= 4) return list;
    return (
        <details>
            <summary className="link inline-block cursor-pointer text-xs leading-6">
                {changes.length} fields set
            </summary>
            {list}
        </details>
    );
}

/** A long text's change as what was removed and added, in words and marks, not two full copies (O-04 criterion 3). */
export function TextDiff({ field, before, after }: { field: string; before: unknown; after: unknown }) {
    const d = textChange(typeof before === 'string' ? before : '', typeof after === 'string' ? after : '');
    return (
        <span data-testid="text-diff" className="whitespace-pre-wrap">
            {field} changed: {d.lead}
            {d.removed && (
                <del className="bg-stuck-bg text-stuck">
                    <span className="sr-only">removed: </span>
                    {d.removed}
                </del>
            )}
            {d.added && (
                <ins className="bg-accent-soft no-underline">
                    <span className="sr-only">added: </span>
                    {d.added}
                </ins>
            )}
            {d.tail}
        </span>
    );
}

function attachmentName(a: Attachment): string {
    return a.title ?? a.file_name ?? a.url ?? a.path ?? a.kind;
}

/** A stored file links to its bytes: one the browser shows opens beside the task, any other is saved
 * by the server's own header. A pointer with no web address stays plain text. */
function AttachmentLink({ a }: { a: Attachment }) {
    const href = a.href ?? (a.url && /^https?:\/\//i.test(a.url) ? a.url : null); // a redacted address is no link
    if (!href) return attachmentName(a);
    return (
        <a href={href} className="link" rel="noreferrer noopener" target={a.opens ? '_blank' : undefined}>
            {attachmentName(a)}
        </a>
    );
}

/** What a click does with a stored file, or why there is nothing to click. */
function attachmentNote(a: Attachment): string {
    if (a.href) return a.opens ? ' · opens in a new tab' : ' · downloads';
    if (a.kind === 'file') return ' · content removed';
    if (a.path) return ' · path only, not stored in Ergon';
    return '';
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
                            <span className="text-muted">[{a.role}]</span> <AttachmentLink a={a} />{' '}
                            <span className="text-muted">
                                {a.kind}
                                {a.size_bytes !== null && ' · ' + size(a.size_bytes)}
                                {attachmentNote(a)} · added by {a.added_by}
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
            <pre
                data-testid="brief"
                // A region that scrolls sideways must take keyboard focus (WCAG 2.1.1).
                tabIndex={0}
                className="panel overflow-x-auto p-4 text-sm"
            >
                {text}
            </pre>
        </section>
    );
}
