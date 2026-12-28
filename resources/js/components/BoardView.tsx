import { router } from '@inertiajs/react';
import { useMemo, useState } from 'react';

import { type BoardColumn, swimlanes } from '../lib/board';
import { asks, canDrop, dropPlace, moveWord, stepPlace, type Targets } from '../lib/moves';
import { type Counts, STATUSES, statusLabel } from '../lib/statuses';
import { useFresh } from '../lib/fresh';
import { useMoved } from '../lib/moved';
import { ago } from '../lib/task-query';
import FlagMarks from './FlagMarks';
import { HoldMark, PriorityMark } from './Marks';
import { RESOLUTIONS, Refusal } from './TaskActions';
import { Moved, rowSignature, type TaskRow } from './TaskTable';

interface Props {
    columns: BoardColumn[];
    counts: Counts;
    lanes: string[];
    by: 'none' | 'lane' | 'holder';
    closedWindowDays: number;
    problem?: string;
    now: Date;
    /** The columns a card in each status may go to (07#9.3); none given, cards do not move. */
    targets?: Targets;
}

/** One card move as the server takes it (POST /board/{key}/move). */
export interface MoveBody {
    to: string;
    before?: string;
    after?: string;
    reason?: string;
    resolution?: string;
}

const box = 'field text-xs';
const plain = 'btn btn-small';

/** A column's header count: the filtered count when the Board is filtered ("100+" when more
 * matched than drawn), else the frame's count for the status (O-07 criteria 1, 4, 5). */
export function columnCount(col: BoardColumn, counts: Counts): string {
    if (col.count !== undefined) return String(col.count) + (col.more ? '+' : '');
    return String(counts[col.status as keyof Counts] ?? 0);
}

/** Where a column's "see more" goes: the List, filtered to the status, closed ones included (O-07 criterion 3). */
export function seeAll(status: string): string {
    const closed = status === 'done' || status === 'dropped';
    return '/tasks?status=' + status + (closed ? '&include_closed=true&sort=-updated_at' : '');
}

/** The Board (07#3.2): a column per status headed by the server's count, optionally one row per lane.
 * A card moves by drag, by Alt+Up and Alt+Down, or by its "Move…" menu (07#9.3, W5-13). */
export default function BoardView({ columns, counts, lanes, by, closedWindowDays, problem, now, targets = {} }: Props) {
    const [dragging, setDragging] = useState<TaskRow | null>(null);
    const [asking, setAsking] = useState<{ key: string; to: string } | null>(null);
    const [refusals, setRefusals] = useState<Record<string, string>>({});
    // Cards a live refresh changed flash as List rows do (O-06 criterion 3); a card that moved up or
    // down in its column says so for a minute (O-11 criterion 1). A move to another column is not a reorder.
    const cards = useMemo(() => columns.flatMap((c) => c.items), [columns]);
    const fresh = useFresh(useMemo(() => new Map(cards.map((t) => [t.id, rowSignature(t)])), [cards]));
    const placed = useMemo(() => cards.map((t) => ({ id: t.status + ':' + t.id, priority: t.priority })), [cards]);
    const moved = useMoved(placed);
    if (problem) {
        return (
            <p
                role="alert"
                data-testid="problem"
                className="rounded-md border border-stuck-line bg-stuck-bg p-3 text-sm text-stuck"
            >
                ⚠ {problem}
            </p>
        );
    }
    const send = (card: TaskRow, body: MoveBody) => {
        setRefusals((r) => ({ ...r, [card.key]: '' }));
        router.post(
            '/board/' + card.key + '/move',
            { ...body, by },
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: () => setAsking(null),
                onError: (errs) =>
                    setRefusals((r) => ({ ...r, [card.key]: errs.board ?? errs.to ?? 'The move was refused.' })),
            },
        );
    };
    // A drop: in the card's own column a reorder; on another, the move at once or its menu when it asks for words.
    const drop = (status: string, keys: string[], onto: string | null) => {
        const card = dragging;
        setDragging(null);
        if (!card || !canDrop(targets, card.status, status)) return;
        if (status === card.status) {
            const place = dropPlace(keys, card.key, onto);
            if (place) send(card, { to: status, ...place });
            return;
        }
        if (asks(card.status, status) === 'nothing') send(card, { to: status });
        else setAsking({ key: card.key, to: status });
    };
    const rows = swimlanes(columns, lanes, by);
    return (
        <div className="space-y-6">
            {rows.map((row) => (
                <section key={row.key} aria-label={row.name || 'Board'} data-testid="swimlane">
                    {row.name && <h2 className="mb-2 text-sm font-semibold">{row.name}</h2>}
                    <div className="flex items-start gap-2.5 overflow-x-auto pb-2">
                        {row.columns.map((col) => {
                            const closed = col.status === 'done' || col.status === 'dropped';
                            const keys = col.items.map((t) => t.key);
                            const refuses = dragging !== null && !canDrop(targets, dragging.status, col.status);
                            const accepts = dragging !== null && !refuses && dragging.status !== col.status;
                            return (
                                <div
                                    key={col.status}
                                    data-testid="column"
                                    data-status={col.status}
                                    data-refuses={refuses ? 'true' : undefined}
                                    className={
                                        'flex w-60 shrink-0 flex-col rounded-lg border border-line bg-panel2 transition-opacity' +
                                        (refuses ? ' opacity-40' : '') +
                                        (accepts ? ' outline-2 -outline-offset-2 outline-accent outline-dashed' : '')
                                    }
                                    onDragOver={(e) => {
                                        if (dragging && canDrop(targets, dragging.status, col.status))
                                            e.preventDefault();
                                    }}
                                    onDrop={(e) => {
                                        e.preventDefault();
                                        drop(col.status, keys, null);
                                    }}
                                >
                                    <h3 className="heading flex items-center justify-between border-b border-line px-3 py-2">
                                        {statusLabel(col.status)}{' '}
                                        <b className="rounded-full bg-panel px-2 text-ink tabular-nums">
                                            <span data-testid="column-count">{columnCount(col, counts)}</span>
                                        </b>
                                    </h3>
                                    {closed && (
                                        <p className="px-3 pt-2 text-xs text-ink2">
                                            last {closedWindowDays} days shown
                                        </p>
                                    )}
                                    {col.items.length === 0 ? (
                                        <p className="p-3 text-center text-sm text-ink2">none</p>
                                    ) : (
                                        <ul className="max-h-[70vh] space-y-2 overflow-y-auto p-2">
                                            {col.items.map((t) => (
                                                <Card
                                                    key={t.id}
                                                    card={t}
                                                    now={now}
                                                    fresh={fresh.has(t.id)}
                                                    moved={moved.get(t.status + ':' + t.id)}
                                                    targets={targets[t.status] ?? []}
                                                    asking={asking?.key === t.key ? asking.to : null}
                                                    refusal={refusals[t.key]}
                                                    onDragStart={() => setDragging(t)}
                                                    onDragEnd={() => setDragging(null)}
                                                    onDropOnto={() => drop(col.status, keys, t.key)}
                                                    onStep={(dir) => {
                                                        const place = stepPlace(keys, t.key, dir);
                                                        if (place) send(t, { to: t.status, ...place });
                                                    }}
                                                    onMove={(body) => send(t, body)}
                                                    onClose={() => setAsking(null)}
                                                />
                                            ))}
                                        </ul>
                                    )}
                                    {(col.more || closed) && (
                                        <a
                                            href={seeAll(col.status)}
                                            data-testid="see-more"
                                            className="link px-3 pb-2 text-xs leading-6"
                                        >
                                            {col.more
                                                ? 'More than shown: see all in the List'
                                                : 'See older in the List'}
                                        </a>
                                    )}
                                </div>
                            );
                        })}
                    </div>
                </section>
            ))}
        </div>
    );
}

export interface CardProps {
    card: TaskRow;
    now: Date;
    /** Changed by the last live refresh: the card flashes. */
    fresh?: boolean;
    /** Moved up or down in its column within the last minute. */
    moved?: 'up' | 'down';
    targets: string[];
    asking: string | null;
    refusal?: string;
    onDragStart: () => void;
    onDragEnd: () => void;
    onDropOnto: () => void;
    onStep: (dir: 'up' | 'down') => void;
    onMove: (body: MoveBody) => void;
    onClose: () => void;
}

export function Card(p: CardProps) {
    const t = p.card;
    const movable = p.targets.length > 0;
    return (
        <li
            data-testid="card"
            draggable={movable}
            onDragStart={(e) => {
                e.dataTransfer.setData('text/plain', t.key);
                p.onDragStart();
            }}
            onDragEnd={p.onDragEnd}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
                e.preventDefault();
                e.stopPropagation();
                p.onDropOnto();
            }}
            onKeyDown={(e) => {
                if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
                    e.preventDefault();
                    p.onStep(e.key === 'ArrowUp' ? 'up' : 'down');
                }
            }}
            data-fresh={p.fresh ? 'true' : undefined}
            className={
                'panel flex flex-col gap-1 p-2.5 text-sm' +
                (movable ? ' cursor-grab' : '') +
                (p.fresh ? ' card-flash' : '')
            }
        >
            <a
                href={`/t/${t.key}`}
                className="link key inline-block self-start leading-6"
                aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"
            >
                {t.key}
            </a>
            {t.status === 'needs_owner' && t.status_reason === 'approval' && (
                <a href="/waiting" className="link self-start">
                    Review in Waiting on me
                </a>
            )}
            <Moved dir={p.moved} /> <span className="font-medium">{t.title}</span>
            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted">
                <PriorityMark priority={t.priority} />
                {t.lane && <span className="rounded border border-line2 px-1.5 text-ink2">{t.lane}</span>}
                {t.status_reason && <span>{t.status_reason}</span>}
                <span className="tabular-nums">{ago(t.status_changed_at, p.now)}</span>
            </div>
            <FlagMarks flags={t.flags} />
            {t.holder && (
                <div className="text-xs" data-testid="card-holder">
                    <HoldMark holder={t.holder} state={t.lease_state} />
                </div>
            )}
            {(t.tags ?? []).length > 0 && (
                <div className="text-xs text-muted">{(t.tags ?? []).slice(0, 3).join(', ')}</div>
            )}
            {movable && <MoveMenu {...p} />}
            <Refusal id={'move-refused-' + t.key} text={p.refusal} />
        </li>
    );
}

/** The card's "Move…" menu: the keyboard and menu equivalent of every drag (07#3.2). */
function MoveMenu(p: CardProps) {
    const t = p.card;
    const [to, setTo] = useState(p.asking ?? p.targets[0] ?? '');
    const [reason, setReason] = useState('');
    const [resolution, setResolution] = useState('wont_do');
    const chosen = p.asking ?? to;
    const need = asks(t.status, chosen);
    return (
        <details open={p.asking !== null} data-testid="move-menu" className="text-xs">
            <summary className="link inline-block cursor-pointer leading-6">Move…</summary>
            <div className="mt-1 flex flex-col gap-1.5">
                <div className="flex gap-1">
                    <button
                        type="button"
                        className={plain}
                        onClick={() => p.onStep('up')}
                        aria-label={'Move ' + t.key + ' up'}
                    >
                        ↑ Up
                    </button>
                    <button
                        type="button"
                        className={plain}
                        onClick={() => p.onStep('down')}
                        aria-label={'Move ' + t.key + ' down'}
                    >
                        ↓ Down
                    </button>
                </div>
                <label className="flex flex-col">
                    Move to
                    <select
                        className={box}
                        value={chosen}
                        onChange={(e) => {
                            setTo(e.target.value);
                            if (p.asking) p.onClose();
                        }}
                    >
                        {p.targets.map((s) => (
                            <option key={s} value={s}>
                                {statusLabel(s)} ({moveWord(t.status, s)})
                            </option>
                        ))}
                    </select>
                </label>
                {need === 'drop' && (
                    <select
                        aria-label="Resolution"
                        className={box}
                        value={resolution}
                        onChange={(e) => setResolution(e.target.value)}
                    >
                        {RESOLUTIONS.map(([v, l]) => (
                            <option key={v} value={v}>
                                {l}
                            </option>
                        ))}
                    </select>
                )}
                {need !== 'nothing' && (
                    <input
                        aria-label="Reason"
                        placeholder={t.status === 'in_review' ? 'What to change (required)' : 'Reason (required)'}
                        className={box}
                        value={reason}
                        onChange={(e) => setReason(e.target.value)}
                    />
                )}
                <button
                    type="button"
                    className={plain}
                    disabled={need !== 'nothing' && reason.trim() === ''}
                    onClick={() => p.onMove({ to: chosen, reason, resolution: need === 'drop' ? resolution : '' })}
                >
                    {moveWord(t.status, chosen)}
                </button>
            </div>
        </details>
    );
}

export { STATUSES };
