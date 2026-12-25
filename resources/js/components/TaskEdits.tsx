import { Form } from '@inertiajs/react';
import { useState } from 'react';

import { Refusal } from './TaskActions';

import type { Editable, LinkRow, TaskFields } from '../lib/task';
import { CONTRACT, FACTS, fieldWords, localTime, present, timeWords, words } from '../lib/task';

/** Field edits in the task page (W5-07): one field at a time with the version the page showed,
 * tags, and links. A stale edit says so; the page reloads and the editor keeps the text, so
 * saving again applies it to the task as it is now. */

const LABELS: Record<string, string> = {
    title: 'Title',
    description: 'Description',
    ...Object.fromEntries(FACTS),
    ...Object.fromEntries(CONTRACT),
};

const box = 'field';
const button = 'btn btn-primary';
const plain = 'btn';
// Keep the page's state (the editor's text) when a refusal comes back (FT-n).
const keep = { preserveScroll: true, preserveState: true };

/** The version an edit is sent with: the one the editor opened on, so a change made meanwhile
 * (even one a live reload brought in) refuses the save as stale; after that refusal, the version
 * now shown, so saving again applies the text to the task as it is now (W5-07a, W5-10b). */
export function sentVersion(opened: string, current: string, refused: boolean): string {
    return refused || opened === '' ? current : opened;
}

/** The break-glass reason the editor prompts for (O-15 criterion 5): asked, never required for a
 * field edit; left blank it is recorded empty. It shows in the history with the edit. */
export function ReasonBox({ id }: { id: string }) {
    return (
        <label htmlFor={id} className="flex flex-col gap-0.5 text-xs font-medium text-ink2">
            Reason (optional, shown in the history)
            <input id={id} name="reason" className="field" placeholder="Why this change?" />
        </label>
    );
}

export function fieldText(v: unknown): string {
    return present(v) ? words(v) : '';
}

/** A field's value as its input takes it: a time as local time in the zone, any other as words. */
function editText(field: Editable, v: unknown, zone: string): string {
    return field.kind === 'time' && typeof v === 'string' ? localTime(v, zone) : fieldText(v);
}

export default function TaskEdits(p: {
    task: TaskFields;
    editable: Editable[];
    linkKinds: string[];
    links: LinkRow[];
    zone?: string;
}) {
    const zone = p.zone ?? 'UTC';
    const version = typeof p.task.version === 'number' ? String(p.task.version) : '';
    return (
        <section aria-label="Edit" className="panel flex flex-col gap-3 p-4">
            <h2 className="heading">Edit</h2>
            <dl className="flex flex-col gap-2 text-sm">
                {p.editable.map((f) => (
                    <FieldEditor
                        key={f.name}
                        taskKey={p.task.key}
                        field={f}
                        current={editText(f, p.task[f.name], zone)}
                        version={version}
                        zone={zone}
                        nowOf={(name) => (present(p.task[name]) ? fieldWords(name, p.task[name], zone) : '')}
                    />
                ))}
            </dl>
            <TagsEditor taskKey={p.task.key} tags={Array.isArray(p.task.tags) ? (p.task.tags as string[]) : []} />
            <LinksEditor taskKey={p.task.key} kinds={p.linkKinds} links={p.links} />
        </section>
    );
}

export function FieldEditor(p: {
    taskKey: string;
    field: Editable;
    current: string;
    version: string;
    zone?: string;
    nowOf?: (name: string) => string;
}) {
    const [open, setOpen] = useState(false);
    const [value, setValue] = useState(p.current);
    const [opened, setOpened] = useState('');
    const [openedText, setOpenedText] = useState('');
    const [openedZone, setOpenedZone] = useState('');
    const label = LABELS[p.field.name] ?? p.field.name;
    const zone = p.zone ?? 'UTC';
    const read = (text: string, at = openedZone) => (p.field.kind === 'time' ? timeWords(text, at) : text);
    const id = 'edit-' + p.field.name;
    const errKey = 'edit_' + p.field.name;
    // Only a stale edit has it: any other refusal keeps the version the editor opened on.
    const staleKey = errKey + '_changed';
    if (!open) {
        return (
            <div className="flex flex-wrap items-baseline gap-2">
                <dt className="min-w-32 text-muted">{label}</dt>
                <dd className="flex flex-1 flex-wrap items-baseline gap-2">
                    <span className="flex-1 whitespace-pre-wrap">
                        {read(p.current, zone) || <span className="text-muted">none</span>}
                    </span>
                    <button
                        type="button"
                        className={plain}
                        aria-label={'Edit ' + label}
                        onClick={() => {
                            setValue(p.current);
                            setOpenedText(p.current);
                            setOpenedZone(zone);
                            setOpened(p.version);
                            setOpen(true);
                        }}
                    >
                        Edit
                    </button>
                </dd>
            </div>
        );
    }
    // An open editor stays a dt/dd group, so the list keeps valid markup (WCAG 1.3.1, W5-11).
    return (
        <div className="flex flex-col gap-1">
            <dt>
                <label htmlFor={id} className="font-medium">
                    {p.field.kind === 'time' ? label + ' (' + openedZone + ')' : label}
                </label>
            </dt>
            <dd>
                <Form
                    action={'/t/' + p.taskKey + '/fields'}
                    method="post"
                    options={keep}
                    onSuccess={() => setOpen(false)}
                    className="flex flex-col gap-1"
                >
                    {({ errors, processing }) => (
                        <>
                            <input type="hidden" name="field" value={p.field.name} />
                            <input
                                type="hidden"
                                name="version"
                                value={sentVersion(opened, p.version, Boolean(errors[staleKey] ?? errors.version))}
                            />
                            {p.field.kind === 'time' && <input type="hidden" name="zone" value={openedZone} />}
                            <Input
                                id={id}
                                field={p.field}
                                value={value}
                                onChange={setValue}
                                described={errors[errKey] ? id + '-refused' : undefined}
                            />
                            <ReasonBox id={id + '-reason'} />
                            <Refusal id={id + '-refused'} text={errors[errKey] ?? errors.field ?? errors.version} />
                            {errors[staleKey] && (
                                <Conflict
                                    field={p.field.name}
                                    changed={changedFields(errors[staleKey], p.field.name)}
                                    opened={read(openedText)}
                                    now={read(p.current, zone)}
                                    mine={read(value)}
                                    nowOf={p.nowOf ?? (() => '')}
                                />
                            )}
                            <div className="flex gap-2">
                                <button
                                    type="submit"
                                    disabled={
                                        processing || (!errors[staleKey] && value === openedText && value === p.current)
                                    }
                                    className={button}
                                >
                                    {processing ? 'Saving…' : errors[staleKey] ? 'Apply mine on top' : 'Save'}
                                </button>
                                <button
                                    type="button"
                                    className={plain}
                                    onClick={() => {
                                        setValue(p.current);
                                        setOpen(false);
                                    }}
                                >
                                    {errors[staleKey] ? 'Discard mine' : 'Cancel'}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            </dd>
        </div>
    );
}

/** The fields a stale edit names (BG-2), the editor's own first; with none named, the editor's own. */
export function changedFields(list: string | undefined, own: string): string[] {
    const names = (list ?? '').split(',').filter((n) => n !== '');
    return [own, ...names.filter((n) => n !== own)];
}

/** The conflict view of BG-2: field by field what changed since the editor opened, beside the
 * owner's own text, which stays in the box until "apply mine on top" or "discard mine". */
export function Conflict(p: {
    field: string;
    changed: string[];
    opened: string;
    now: string;
    mine: string;
    nowOf: (name: string) => string;
}) {
    return (
        <div data-testid="conflict" className="rounded-md border border-edge p-2">
            <p className="font-medium">Changed since you opened it</p>
            <dl className="flex flex-col gap-1">
                {p.changed.map((name) => (
                    <div key={name} data-testid="conflict-field">
                        <dt className="font-medium">{LABELS[name] ?? name}</dt>
                        {name === p.field ? (
                            <dd className="flex flex-col">
                                <span>When you opened it: {p.opened || 'none'}</span>
                                <span>Now: {p.now || 'none'}</span>
                                <span>Yours: {p.mine || 'none'}</span>
                            </dd>
                        ) : (
                            <dd>Now: {p.nowOf(name) || 'none'}</dd>
                        )}
                    </div>
                ))}
            </dl>
        </div>
    );
}

function Input(p: { id: string; field: Editable; value: string; onChange: (v: string) => void; described?: string }) {
    const common = { id: p.id, name: 'value', value: p.value, 'aria-describedby': p.described, className: box };
    if (p.field.kind === 'markdown') {
        return <textarea {...common} rows={4} onChange={(e) => p.onChange(e.target.value)} />;
    }
    if (p.field.kind === 'choice' && (p.field.options ?? []).length > 0) {
        const options = p.field.options ?? [];
        return (
            <select {...common} onChange={(e) => p.onChange(e.target.value)}>
                {p.field.optional && <option value="">none</option>}
                {!options.includes(p.value) && !(p.field.optional && p.value === '') && (
                    <option value={p.value}>{p.value || 'none'}</option>
                )}
                {options.map((o) => (
                    <option key={o} value={o}>
                        {o}
                    </option>
                ))}
            </select>
        );
    }
    const type = { number: 'number', time: 'datetime-local' }[p.field.kind as string] ?? 'text';
    // A stored time may have seconds; without a step of one the browser refuses to send them.
    const step = p.field.kind === 'time' && p.value.length > '2026-03-31T17:00'.length ? 1 : undefined;
    return <input {...common} type={type} step={step} onChange={(e) => p.onChange(e.target.value)} />;
}

export function TagsEditor({ taskKey, tags }: { taskKey: string; tags: string[] }) {
    return (
        <div className="flex flex-col gap-2 text-sm">
            <p>
                <span className="font-medium">Tags</span>{' '}
                {tags.length > 0 ? tags.join(', ') : <span className="text-muted">none</span>}
            </p>
            <Form
                action={'/t/' + taskKey + '/tags'}
                method="post"
                options={keep}
                resetOnSuccess
                className="flex flex-wrap items-start gap-2"
            >
                {({ errors, processing }) => (
                    <>
                        <input
                            name="names"
                            aria-label="Tag names"
                            placeholder="tag names, comma separated"
                            required
                            className={box}
                        />
                        <button type="submit" name="op" value="tag" disabled={processing} className={plain}>
                            Add tags
                        </button>
                        <button type="submit" name="op" value="untag" disabled={processing} className={plain}>
                            Remove tags
                        </button>
                        <Refusal id="tags-refused" text={errors.tags ?? errors.names ?? errors.op} />
                    </>
                )}
            </Form>
        </div>
    );
}

export function LinksEditor({ taskKey, kinds, links }: { taskKey: string; kinds: string[]; links: LinkRow[] }) {
    return (
        <div className="flex flex-col gap-2 text-sm">
            <span className="font-medium">Links</span>
            <ul className="flex flex-col gap-1">
                {links.map((l) => (
                    <li key={l.id} className="flex items-center gap-2">
                        <span>
                            {l.inbound ? l.kind + ' (from)' : l.kind} {l.other.key} {l.other.title}
                        </span>
                        <Form action={'/t/' + taskKey + '/links/remove'} method="post" options={keep}>
                            {({ processing }) => (
                                <>
                                    <input type="hidden" name="link" value={l.id} />
                                    <button
                                        type="submit"
                                        disabled={processing}
                                        className={plain}
                                        aria-label={'Remove link to ' + l.other.key}
                                    >
                                        Remove
                                    </button>
                                </>
                            )}
                        </Form>
                    </li>
                ))}
            </ul>
            <Form
                action={'/t/' + taskKey + '/links'}
                method="post"
                options={keep}
                resetOnSuccess
                className="flex flex-wrap items-start gap-2"
            >
                {({ errors, processing }) => (
                    <>
                        <select name="kind" aria-label="Link kind" className={box} defaultValue={kinds[0]}>
                            {kinds.map((k) => (
                                <option key={k} value={k}>
                                    {k}
                                </option>
                            ))}
                        </select>
                        <input
                            name="other"
                            aria-label="Other task"
                            placeholder="Other task, e.g. ERG-12"
                            required
                            className={box}
                        />
                        <input name="note" aria-label="Link note" placeholder="Note (optional)" className={box} />
                        <label className="flex items-center gap-1">
                            <input type="checkbox" name="inbound" value="1" /> points here
                        </label>
                        <button type="submit" disabled={processing} className={plain}>
                            Add link
                        </button>
                        <Refusal id="link-refused" text={errors.link ?? errors.other ?? errors.kind} />
                    </>
                )}
            </Form>
        </div>
    );
}
