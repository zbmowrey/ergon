import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { STATUSES } from '../lib/statuses';
import { refetchHandlers, type Trouble as T } from '../lib/trouble';
import BoardView from './BoardView';
import Frame from './Frame';
import TaskTable from './TaskTable';

// W5-17: a page that could not read the server keeps what it shows, greyed and marked not current, with Retry.

const at = new Date('2026-12-15T12:00:00Z');
const row = {
    id: 'a',
    key: 'E-1',
    title: 'First',
    status: 'inbox',
    priority: 'high',
    lane: 'opus',
    status_changed_at: '2026-12-15T11:00:00Z',
};

function frame(live: { status: string; notLive: boolean; trouble?: T | null }, body = <p>rows</p>) {
    return renderToStaticMarkup(
        <Frame view="list" counts={{ inbox: 4 }} live={{ ...live, updatedAt: at, retry: () => undefined }}>
            {body}
        </Frame>,
    );
}

describe('refetchHandlers', () => {
    it('O01_AC5 records a failed read once, keeps when it began, and clears on the next good read', () => {
        const box: { t: T | null } = { t: null };
        const set = (f: (p: T | null) => T | null) => (box.t = f(box.t));
        let clock = 1;
        const h = refetchHandlers(set, () => new Date(clock++ * 1000));
        expect(h.onNetworkError()).toBe(false);
        expect(h.onNetworkError()).toBe(false);
        expect(box.t).toEqual({ kind: 'unreachable', since: new Date(1000) });
        expect(h.onHttpException()).toBe(false);
        expect(box.t?.kind).toBe('server');
        h.onSuccess();
        expect(box.t).toBeNull();
        // A read that carries a form's refusal is a good read too.
        h.onNetworkError();
        h.onError();
        expect(box.t).toBeNull();
    });
});

describe('markers when the refresh fails', () => {
    it('S17_AC2 the List keeps its last markers, greyed, and says they are not current', () => {
        const flagged = {
            ...row,
            attention: 'stuck',
            flags: [
                {
                    code: 'heartbeat_late',
                    level: 'stuck',
                    since: '2026-12-15T11:00:00Z',
                    message: 'no heartbeat for 14 min',
                },
            ],
        };
        const html = frame(
            { status: 'connected', notLive: false, trouble: { kind: 'unreachable', since: at } },
            <TaskTable rows={[flagged]} filtered={false} now={at} />,
        );
        expect(html).toContain('data-testid="flag"');
        expect(html).toContain('no heartbeat for 14 min');
        expect(html).toContain('counts and markers as of');
        expect(html).toContain('data-stale="true"');
    });
});

describe('a view that cannot read the server', () => {
    it('O01_AC5 the List says so with a Retry and keeps its rows, marked not current', () => {
        const html = frame(
            { status: 'connected', notLive: false, trouble: { kind: 'unreachable', since: at } },
            <TaskTable rows={[row]} filtered={false} now={at} />,
        );
        expect(html).toContain('data-testid="trouble"');
        expect(html).toContain('Could not reach Ergon.');
        expect(html).toContain('not now.');
        expect(html).toContain('>Retry</button>');
        expect(html).toContain('data-testid="task-row"');
        expect(html).toContain('data-stale="true"');
    });

    it('O07_AC6 the Board keeps its cards greyed and never shows its counts as current while offline', () => {
        const columns = STATUSES.map((s) => ({
            status: s.status,
            items: s.status === 'inbox' ? [row] : [],
            more: false,
        }));
        const board = (
            <BoardView columns={columns} counts={{ inbox: 4 }} lanes={[]} by="none" closedWindowDays={7} now={at} />
        );
        for (const live of [
            { status: 'disconnected', notLive: true },
            { status: 'connected', notLive: false, trouble: { kind: 'server', since: at } as T },
        ]) {
            const html = frame(live, board);
            expect(html).toContain('data-testid="card"');
            expect(html.match(/class="[^"]*stale/g)?.length).toBe(2);
            expect(html).toContain('counts and markers as of');
            expect(html).toContain('not current');
        }
        expect(frame({ status: 'connected', notLive: false }, board)).not.toContain('stale');
    });

    it('S15_AC3 a failed catch-up says the page is not current and offers a reload', () => {
        const html = frame({ status: 'connected', notLive: false, trouble: { kind: 'behind', since: at } });
        expect(html).toContain('may have missed changes: the catch-up read failed');
        expect(html).toContain('>Reload</button>');
    });
});
