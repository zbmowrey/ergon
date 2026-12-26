// What a page shows when it could not read the server (O-01 criterion 5, O-04 criterion 6, O-07
// criterion 6, S-15 criterion 3, W5-17): what it already shows stays, marked not current, with a way
// to try again. Nothing is presented as current while it is stale.

/** Why the page is not current: the server could not be reached, answered with an error, or the
 * catch-up read after a reconnect failed, so changes may be missing. */
export interface Trouble {
    kind: 'unreachable' | 'server' | 'behind';
    /** When the trouble was first seen. */
    since: Date;
}

/** The visit callbacks a refetch passes to Inertia so its failure is seen, not shown as Inertia's error page. */
export interface VisitHandlers {
    onSuccess: () => void;
    /** The read worked, and the page carries a refusal that waits for a form. */
    onError: () => void;
    onNetworkError: () => boolean;
    onHttpException: () => boolean;
}

/** Handlers that record a failed read (keeping the first time it was seen) and clear it on success. */
export function refetchHandlers(
    set: (next: (prev: Trouble | null) => Trouble | null) => void,
    now: () => Date = () => new Date(),
): VisitHandlers {
    const fail = (kind: Trouble['kind']) => {
        set((prev) => (prev && prev.kind === kind ? prev : { kind, since: now() }));
        return false;
    };
    return {
        onSuccess: () => set(() => null),
        onError: () => set(() => null),
        onNetworkError: () => fail('unreachable'),
        onHttpException: () => fail('server'),
    };
}

/** The sentence that says what went wrong and since when what is shown was current. */
export function troubleWords(t: Trouble, currentAt: Date): string {
    const what = {
        unreachable: 'Could not reach Ergon.',
        server: 'Ergon answered with an error.',
        behind: 'This page may have missed changes: the catch-up read failed.',
    }[t.kind];
    return what + ' What you see was current at ' + currentAt.toLocaleTimeString() + ', not now.';
}

/** The button's word: a failed catch-up offers a reload of the whole page, the rest a retry of the read. */
export function retryWord(t: Trouble): string {
    return t.kind === 'behind' ? 'Reload' : 'Retry';
}
