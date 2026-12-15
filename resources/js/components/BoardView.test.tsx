import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { STATUSES } from '../lib/statuses';
import BoardView from './BoardView';

const empty = STATUSES.map((s) => ({ status: s.status, items: [], more: false }));
const row = {
    id: 'x',
    key: 'E-1',
    title: 'First',
    status: 'inbox',
    priority: 'high',
    lane: 'opus',
    status_changed_at: '2026-01-01T00:00:00Z',
};
const props = {
    counts: { inbox: 12, done: 40 },
    lanes: ['opus', 'sonnet'],
    closedWindowDays: 7,
    now: new Date('2026-01-01T01:00:00Z'),
};

describe('BoardView', () => {
    it('O07_AC1 O07_AC4 heads each status column with the server count, not the cards drawn, over a list that scrolls', () => {
        const columns = [{ ...empty[0], items: [row] }, ...empty.slice(1)];
        const html = renderToStaticMarkup(<BoardView {...props} columns={columns} by="none" />);
        expect(html).toContain('<span data-testid="column-count">12</span>');
        expect(html.match(/data-testid="card"/g)).toHaveLength(1);
        expect(html).toContain('overflow-y-auto');
        expect(html).toContain('last 7 days shown');
        expect(html).toContain('none');
    });

    it('shows the holder and lease state on a held card (W5-08)', () => {
        const held = { ...row, id: 'y', key: 'E-2', holder: 'worker-1', lease_state: 'live' };
        const columns = [{ ...empty[0], items: [row, held] }, ...empty.slice(1)];
        const html = renderToStaticMarkup(<BoardView {...props} columns={columns} by="none" />);
        expect(html.match(/data-testid="card-holder"/g)).toHaveLength(1);
        expect(html).toContain('worker-1 · lease live');
    });

    it('draws a swimlane per lane, empty ones too', () => {
        const columns = [{ ...empty[0], items: [row] }, ...empty.slice(1)];
        const html = renderToStaticMarkup(<BoardView {...props} columns={columns} by="lane" />);
        expect(html.match(/data-testid="swimlane"/g)).toHaveLength(2);
        expect(html).toContain('>sonnet<');
    });

    it('O16_AC4 S30_AC2 gives a card a Move menu and Alt+Up/Down, the keyboard way of every drag, and none without targets (W5-13)', () => {
        const columns = [{ ...empty[0], items: [row] }, ...empty.slice(1)];
        const targets = { inbox: ['ready', 'blocked', 'dropped'] };
        const html = renderToStaticMarkup(<BoardView {...props} columns={columns} by="none" targets={targets} />);
        expect(html).toContain('data-testid="move-menu"');
        expect(html).toContain('draggable="true"');
        expect(html).toContain('Ready (Ready)');
        expect(html).toContain('Blocked (Block)');
        expect(html).toContain('Move E-1 up');
        expect(html).toContain('aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"');
        const still = renderToStaticMarkup(<BoardView {...props} columns={columns} by="none" />);
        expect(still).not.toContain('data-testid="move-menu"');
    });

    it('says the problem instead of columns', () => {
        const html = renderToStaticMarkup(<BoardView {...props} columns={[]} by="none" problem="bad" />);
        expect(html).toContain('role="alert"');
        expect(html).not.toContain('data-testid="column"');
    });
});
