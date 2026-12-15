import type { TaskRow } from '../components/TaskTable';
import { STATUSES } from './statuses';

/** One column as the server sends it. */
export interface BoardColumn {
    status: string;
    items: TaskRow[];
    more: boolean;
    /** The matching cards when the Board is filtered (O-07 criterion 5); a floor when more is set. */
    count?: number;
}

/** The cards of one swimlane in each status, in the server's order. */
export interface Lane {
    key: string;
    name: string;
    columns: BoardColumn[];
}

/** The lane word for a card with none. */
export const NO_LANE = 'No lane';

/** The row for cards nobody holds. */
export const NO_HOLDER = 'Nobody holds';

/**
 * Groups the columns' cards into swimlanes by lane (07#3.2, O-18). Every lane in `lanes` shows, even
 * with no cards; a card with no lane or one not in the list goes to its own row. With `by` none there is
 * one row holding every card.
 */
export function swimlanes(columns: BoardColumn[], lanes: string[], by: 'none' | 'lane' | 'holder'): Lane[] {
    if (by === 'none') {
        return [{ key: '', name: '', columns }];
    }
    if (by === 'holder') {
        return holderLanes(columns);
    }
    const keys = [...lanes];
    for (const col of columns) {
        for (const t of col.items) {
            const k = t.lane ?? '';
            if (!keys.includes(k)) {
                keys.push(k);
            }
        }
    }
    return keys.map((k) => ({
        key: k,
        name: k === '' ? NO_LANE : k,
        columns: STATUSES.map(({ status }) => {
            const col = columns.find((c) => c.status === status);
            return {
                status,
                more: col?.more ?? false,
                count: col?.count,
                items: (col?.items ?? []).filter((t) => (t.lane ?? '') === k),
            };
        }),
    }));
}

/** One row per holder with cards (by handle), then the row of cards nobody holds (O-18 criterion 1). */
function holderLanes(columns: BoardColumn[]): Lane[] {
    const keys = new Set<string>();
    for (const col of columns) {
        for (const t of col.items) keys.add(t.holder ?? '');
    }
    const sorted = [...keys].sort((a, b) => (a === '' ? 1 : b === '' ? -1 : a.localeCompare(b)));
    return sorted.map((k) => ({
        key: k,
        name: k === '' ? NO_HOLDER : k,
        columns: STATUSES.map(({ status }) => {
            const col = columns.find((c) => c.status === status);
            return {
                status,
                more: col?.more ?? false,
                items: (col?.items ?? []).filter((t) => (t.holder ?? '') === k),
            };
        }),
    }));
}
