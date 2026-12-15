import { router } from '@inertiajs/react';
import { useState } from 'react';

import { type BoardColumn, swimlanes } from '../lib/board';
import { holdWords } from '../lib/lease';
import { asks, canDrop, dropPlace, moveWord, stepPlace, type Targets } from '../lib/moves';
import { type Counts, STATUSES, statusLabel } from '../lib/statuses';
import { ago } from '../lib/task-query';
import { RESOLUTIONS, Refusal } from './TaskActions';
import type { TaskRow } from './TaskTable';

interface Props {
    columns: BoardColumn[];
    counts: Counts;
    lanes: string[];
    by: 'none' | 'lane';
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

const box = 'rounded-md border border-edge bg-panel px-2 py-1 text-xs';
const plain = 'rounded-md border border-edge px-2 py-0.5 text-xs disabled:opacity-50';

/** The Board (07#3.2): a column per status headed by the server's count, optionally one row per lane.
 * A card moves by drag, by Alt+Up and Alt+Down, or by its "Move…" menu (07#9.3, W5-13). */
export default function BoardView({ columns, counts, lanes, by, closedWindowDays, problem, now, targets = {} }: Props) {
    const [dragging, setDragging] = useState<TaskRow | null>(null);
    const [asking, setAsking] = useState<{ key: string; to: string } | null>(null);
    const [refusals, setRefusals] = useState<Record<string, string>>({});
    if (problem) {
        return (
            <p role="alert" data-testid="problem" className="text-sm">
                ⚠ {problem}
            </p>
        );
    }
    const send = (card: TaskRow, body: MoveBody) => {
        setRefusals((r) => ({ ...r, [card.key]: '' }));
        router.post('/board/' + card.key + '/move', { ...body, by } as Record<string, string>, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => setAsking(null),
            onError: (errs) =>
                setRefusals((r) => ({ ...r, [card.key]: errs.board ?? errs.to ?? 'The move was refused.' })),
        });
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
                    {row.name && <h2 className="mb-2 font-semibold">{row.name}</h2>}
                    <div className="flex gap-3 overflow-x-auto">
                        {row.columns.map((col) => {
                            const closed = col.status === 'done' || col.status === 'dropped';
                            const keys = col.items.map((t) => t.key);
                            const refuses = dragging !== null && !canDrop(targets, dragging.status, col.status);
                            return (
                                <div
                                    key={col.status}
                                    data-testid="column"
                                    data-status={col.status}
                                    data-refuses={refuses ? 'true' : undefined}
                                    className={'w-56 shrink-0' + (refuses ? ' opacity-40' : '')}
                                    onDragOver={(e) => {
                                        if (dragging && canDrop(targets, dragging.status, col.status))
                                            e.preventDefault();
                                    }}
                                    onDrop={(e) => {
                                        e.preventDefault();
                                        drop(col.status, keys, null);
                                    }}
                                >
                                    <h3 className="mb-1 text-sm font-semibold">
                                        {statusLabel(col.status)}{' '}
                                        <span data-testid="column-count">
                                            {counts[col.status as keyof Counts] ?? 0}
                                        </span>
                                    </h3>
                                    {closed && (
                                        <p className="text-xs text-gray-500">last {closedWindowDays} days shown</p>
                                    )}
                                    {col.items.length === 0 ? (
                                        <p className="text-sm text-gray-500">none</p>
                                    ) : (
                                        <ul className="max-h-96 space-y-2 overflow-y-auto">
                                            {col.items.map((t) => (
                                                <Card
                                                    key={t.id}
                                                    card={t}
                                                    now={now}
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
                                    {col.more && <p className="mt-1 text-xs text-gray-500">more tasks than shown</p>}
                                </div>
                            );
                        })}
                    </div>
                </section>
            ))}
        </div>
    );
}

interface CardProps {
    card: TaskRow;
    now: Date;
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

function Card(p: CardProps) {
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
            className="rounded border border-gray-200 p-2 text-sm"
        >
            <a href={`/t/${t.key}`} className="underline" aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown">
                {t.key}
            </a>{' '}
            {t.title}
            <div className="text-xs text-gray-600">
                {t.priority}
                {t.lane ? ` · ${t.lane}` : ''}
                {t.status_reason ? ` · ${t.status_reason}` : ''}
                {' · '}
                {ago(t.status_changed_at, p.now)}
            </div>
            {t.holder && (
                <div className="text-xs" data-testid="card-holder">
                    {holdWords(t.holder, t.lease_state)}
                </div>
            )}
            {(t.tags ?? []).length > 0 && (
                <div className="text-xs text-gray-600">{(t.tags ?? []).slice(0, 3).join(', ')}</div>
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
        <details open={p.asking !== null} data-testid="move-menu" className="mt-1 text-xs">
            <summary className="cursor-pointer underline">Move…</summary>
            <div className="mt-1 flex flex-col gap-1">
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
