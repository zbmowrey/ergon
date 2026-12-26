// A form post and a read of the page take turns (ERG-2410). Every request reads the session when it
// starts and writes it back when it ends, so a live reload that overlaps a post writes back the
// session from before it: the refusal the post left there is lost, and the form closes as if saved.

import type { http } from '@inertiajs/react';

const HEADER = 'X-Ergon-Turn';

/** A save waits this long for reads under way, then goes: a read that hangs must not hold it for good. */
export const WAIT_MAX_MS = 5000;

/** Who may be under way: a write runs alone, reads run side by side; each waits for what came before it. */
export class Turns {
    private readonly open = new Map<string, { write: boolean; done: Promise<void>; end: () => void }>();

    constructor(private readonly maxMs = WAIT_MAX_MS) {}

    /** Resolves when the request may be sent. */
    async take(id: string, write: boolean): Promise<void> {
        // A visit sent on under its own id (a redirect Inertia follows itself) must not wait for itself.
        if (this.open.has(id)) return;
        const ahead = [...this.open.values()].filter((t) => write || t.write).map((t) => t.done);
        let end = () => {};
        const done = new Promise<void>((resolve) => {
            end = resolve;
        });
        this.open.set(id, { write, done, end });
        const clear = Promise.all(ahead);
        await (write ? Promise.race([clear, new Promise((resolve) => setTimeout(resolve, this.maxMs))]) : clear);
    }

    /** The request has ended, in any way: what waited for it goes on. */
    end(id: string): void {
        this.open.get(id)?.end();
        this.open.delete(id);
    }
}

interface Visit {
    id: string;
    headers: Record<string, string>;
}

/** A request as Inertia's http.onRequest hands it over. */
export type Config = Parameters<Parameters<typeof http.onRequest>[0]>[0];

/** The parts of Inertia the turns hang on. */
export interface Hooks {
    onBefore: (fn: (visit: Visit) => void) => void;
    onRequest: (fn: (config: Config) => Promise<Config>) => void;
    onFinish: (fn: (visit: Visit) => void) => void;
}

/** Makes every Inertia visit take its turn. The header carries the visit's id to its request and is not sent. */
export function takeTurns(on: Hooks, turns = new Turns()): void {
    on.onBefore((visit) => {
        visit.headers[HEADER] = visit.id;
    });
    on.onRequest(async (config) => {
        const { [HEADER]: id, ...headers } = config.headers ?? {};
        // A visit cancelled before its request has finished already: a turn would never end.
        if (typeof id === 'string' && !config.signal?.aborted) {
            await turns.take(id, !['get', 'query'].includes(config.method.toLowerCase()));
        }
        return { ...config, headers };
    });
    on.onFinish((visit) => turns.end(visit.id));
}
