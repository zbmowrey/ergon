import { describe, expect, it } from 'vite-plus/test';

import { type Config, takeTurns, Turns } from './turns';

const tick = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

/** Inertia's hooks, fired by hand: visit() asks to send a request, finish() ends it. */
function fakeInertia() {
    let before: (visit: { id: string; headers: Record<string, string> }) => void = () => {};
    let request = (c: Config) => Promise.resolve(c);
    let finish = before;
    const sent: string[] = [];
    const headers: unknown[] = [];
    takeTurns({
        onBefore: (fn) => (before = fn),
        onRequest: (fn) => (request = fn),
        onFinish: (fn) => (finish = fn),
    });
    const visit = async (id: string, method: 'get' | 'post', signal?: AbortSignal) => {
        const v = { id, headers: { Accept: 'text/html' } };
        before(v);
        void request({ method, url: '/t/ERG-1', headers: v.headers, signal }).then((c) => {
            sent.push(id);
            headers.push(c.headers);
        });
        await tick();
    };
    const end = async (id: string) => {
        finish({ id, headers: {} });
        await tick();
    };
    return { sent, headers, visit, end };
}

describe('takeTurns', () => {
    it('ERG-2410 sends a post only after the reload under way has ended', async () => {
        const page = fakeInertia();
        await page.visit('reload', 'get');
        await page.visit('post', 'post');
        expect(page.sent).toEqual(['reload']);
        await page.end('reload');
        expect(page.sent).toEqual(['reload', 'post']);
    });

    it('ERG-2410 holds a reload until the post and its redirect have ended', async () => {
        const page = fakeInertia();
        await page.visit('post', 'post');
        await page.visit('reload', 'get');
        expect(page.sent).toEqual(['post']);
        await page.end('post');
        expect(page.sent).toEqual(['post', 'reload']);
    });

    it('lets reads run side by side and sends no header of its own', async () => {
        const page = fakeInertia();
        await page.visit('a', 'get');
        await page.visit('b', 'get');
        expect(page.sent).toEqual(['a', 'b']);
        expect(page.headers).toEqual([{ Accept: 'text/html' }, { Accept: 'text/html' }]);
    });

    it('gives no turn to a visit cancelled before its request, so nothing waits for it', async () => {
        const page = fakeInertia();
        await page.visit('gone', 'post', AbortSignal.abort());
        await page.visit('reload', 'get');
        expect(page.sent).toEqual(['gone', 'reload']);
    });

    it('sends a post after the longest wait when a read hangs', async () => {
        const turns = new Turns(5);
        await turns.take('hung', false);
        await expect(turns.take('post', true)).resolves.toBeUndefined();
    });

    it('does not let a visit that is sent on under its own id wait for itself', async () => {
        const turns = new Turns();
        await turns.take('post', true);
        await expect(turns.take('post', false)).resolves.toBeUndefined();
    });

    it('lets the next go on when a visit is cancelled while it waits', async () => {
        const turns = new Turns();
        await turns.take('reload', false);
        void turns.take('post', true);
        const next = turns.take('later', false);
        turns.end('post');
        await expect(next).resolves.toBeUndefined();
    });
});
