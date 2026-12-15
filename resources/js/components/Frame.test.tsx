import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import Frame from './Frame';

const render = (counts: Record<string, number>, live = { status: 'connected', notLive: false }) =>
    renderToStaticMarkup(
        <Frame view="list" counts={counts} live={live}>
            <p>body</p>
        </Frame>,
    );

describe('Frame', () => {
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

    it('says Live in words, and Not live when the socket is gone', () => {
        expect(render({})).toMatch(/data-testid="live"[^>]*>.*Live<\/p>/);
        expect(render({}, { status: 'failed', notLive: true })).toContain('Not live: reload to refresh');
    });
});
