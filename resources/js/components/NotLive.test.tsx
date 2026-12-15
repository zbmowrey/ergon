import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import NotLive from './NotLive';

describe('NotLive', () => {
    it('says not live in words with a mark, as an alert', () => {
        const html = renderToStaticMarkup(<NotLive />);
        expect(html).toContain('role="alert"');
        expect(html).toContain('<strong>Not live.</strong>');
        expect(html).toContain('every 30 seconds');
        expect(html).not.toContain('Last update');
    });

    it('says when the page last updated', () => {
        const at = new Date(2026, 11, 15, 9, 30, 5);
        expect(renderToStaticMarkup(<NotLive updatedAt={at} />)).toContain('Last update ' + at.toLocaleTimeString());
    });
});
