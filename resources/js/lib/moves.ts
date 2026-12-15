// Moving a card on the Board (07#9.3, W5-13). The server names the columns a card may go to
// (the targets prop); these helpers decide what a move asks for and where a reorder lands.

/** For each status, the other columns a card in it may be dropped on (from the server). */
export type Targets = Record<string, string[]>;

/** What a move needs from the owner before it is sent: nothing, a reason, or a reason and a resolution. */
export type Asks = 'nothing' | 'reason' | 'drop';

/** The operation a move between two columns is, in words, for the menu (07#9.3). */
export function moveWord(from: string, to: string): string {
    if (to === 'blocked') return 'Block';
    if (to === 'dropped') return 'Drop';
    if (to === 'inbox')
        return from === 'done' || from === 'dropped' ? 'Reopen' : from === 'blocked' ? 'Unblock' : 'Unready';
    if (to === 'done') return 'Accept review';
    if (from === 'in_review') return 'Request changes';
    if (from === 'needs_owner') return 'Approve';
    if (from === 'blocked') return 'Unblock';
    if (from === 'claimed' || from === 'in_progress') return 'Release (take back)';
    return 'Ready';
}

/** What the move asks for (BG-1): a drop needs a resolution and a reason; block, release, reopen and
 * request changes need a reason (or a note); the rest go at once. */
export function asks(from: string, to: string): Asks {
    if (to === 'dropped') return 'drop';
    if (to === 'blocked') return 'reason';
    if (to === 'inbox' && (from === 'done' || from === 'dropped')) return 'reason';
    if (to === 'ready' && (from === 'claimed' || from === 'in_progress' || from === 'in_review')) return 'reason';
    return 'nothing';
}

/** True when a card in `from` may be dropped on `to`: its own column (a reorder) or a target. */
export function canDrop(targets: Targets, from: string, to: string): boolean {
    return from === to || (targets[from] ?? []).includes(to);
}

/** The neighbour a one-step reorder lands next to (Alt+Up, Alt+Down): before the card above, or
 * after the card below; null at either end. */
export function stepPlace(keys: string[], key: string, dir: 'up' | 'down'): { before?: string; after?: string } | null {
    const i = keys.indexOf(key);
    if (i < 0) return null;
    if (dir === 'up') return i > 0 ? { before: keys[i - 1] } : null;
    return i < keys.length - 1 ? { after: keys[i + 1] } : null;
}

/** Where a card dropped on another card of its column lands: before that card, or after the last
 * card when dropped on the column itself. */
export function dropPlace(
    keys: string[],
    key: string,
    onto: string | null,
): { before?: string; after?: string } | null {
    const rest = keys.filter((k) => k !== key);
    if (onto !== null && onto !== key) return { before: onto };
    const last = rest[rest.length - 1];
    return onto === null && last !== undefined ? { after: last } : null;
}
