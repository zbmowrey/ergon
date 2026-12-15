import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import Frame from './Frame';

const render = (
    counts: Record<string, number>,
    live: { status: string; notLive: boolean; updatedAt?: Date } = { status: 'connected', notLive: false },
) =>
    renderToStaticMarkup(
        <Frame view="list" counts={counts} live={live}>
            <p>body</p>
        </Frame>,
    );

describe('Frame', () => {
    it('O08_AC4 shows the stuck count from the view, one click to attention=stuck', () => {
        const html = renderToStaticMarkup(
            <Frame view="board" counts={{}} stuck={3} live={{ status: 'connected', notLive: false }}>
                <p>body</p>
            </Frame>,
        );
        expect(html).toContain('href="/tasks?attention=stuck"');
        expect(html).toContain('Stuck <strong>3</strong>');
        expect(render({})).not.toContain('stuck-count');
    });

    it('shows each status with its count, the open total and the view', () => {
        const html = render({ inbox: 3, ready: 2, done: 7 });
        expect(html).toContain('Inbox <strong>3</strong>');
        expect(html).toContain('Ready <strong>2</strong>');
        expect(html).toContain('Done <strong>7</strong>');
        expect(html).toContain('Open <strong>5</strong>');
        expect(html).toContain('href="/tasks?status=inbox"');
        expect(html).toContain('aria-current="page"');
        expect(html).toContain('<p>body</p>');
    });

    it('shows 0 for every status when there are no tasks, never a gap', () => {
        const html = render({});
        expect(html).toContain('Blocked <strong>0</strong>');
        expect(html).toContain('Open <strong>0</strong>');
    });

    it('O10_AC1 links Waiting on me with the count of tasks needing the owner or in review', () => {
        const html = render({ needs_owner: 2, in_review: 3, inbox: 9 });
        expect(html).toContain('href="/waiting"');
        expect(html).toContain('<strong data-testid="waiting-count">5</strong>');
    });

    it('O10_AC4 shows a waiting count of 0 rather than leaving it out', () => {
        expect(render({ inbox: 4 })).toContain('<strong data-testid="waiting-count">0</strong>');
    });

    it('O06_AC4 says Live in words, and Not live when the socket is gone', () => {
        expect(render({})).toMatch(/data-testid="live"[^>]*>.*Live<\/p>/);
        expect(render({}, { status: 'failed', notLive: true })).toContain('Not live: reload to refresh');
    });

    it('shows the not-live banner only when the page is not live (W5-04)', () => {
        expect(render({})).not.toContain('data-testid="not-live"');
        const at = new Date(2026, 11, 15, 9, 30, 5);
        const html = render({}, { status: 'failed', notLive: true, updatedAt: at });
        expect(html).toContain('data-testid="not-live"');
        expect(html).toContain('Last update ' + at.toLocaleTimeString());
    });
});
