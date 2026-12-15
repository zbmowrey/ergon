import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { columnCount, seeAll } from './BoardView';
import FilterBar from './FilterBar';

// W5-17: the Board's filters, its filtered counts, and the way to see more of done and dropped.

describe('the Board filter bar', () => {
    it('O07_AC5 offers the filters the Board honours and shows the active ones', () => {
        const html = renderToStaticMarkup(
            <FilterBar
                filters={{ project: 'ergon' }}
                lanes={['opus']}
                tags={['ui']}
                onChange={() => undefined}
                board
            />,
        );
        expect(html).toContain('name="priority"');
        expect(html).toContain('name="tag"');
        expect(html).not.toContain('name="q"');
        expect(html).not.toContain('name="sort"');
        expect(html).toContain('Project: ergon');
    });

    it('O02_AC4 an unknown tag is shown as unknown and can be removed', () => {
        const html = renderToStaticMarkup(
            <FilterBar filters={{ tag: 'gone' }} lanes={[]} tags={['ui']} onChange={() => undefined} />,
        );
        expect(html).toContain('Tag: gone (unknown) ✕');
        expect(html).toContain('aria-label="Remove Tag: gone (unknown)"');
        expect(html).toContain('>gone (unknown)</option>');
    });
});

describe('Board columns', () => {
    it('O07_AC5 a filtered column is headed by its filtered count, a floor when more matched', () => {
        const counts = { inbox: 40 };
        expect(columnCount({ status: 'inbox', items: [], more: false }, counts)).toBe('40');
        expect(columnCount({ status: 'inbox', items: [], more: false, count: 3 }, counts)).toBe('3');
        expect(columnCount({ status: 'inbox', items: [], more: true, count: 100 }, counts)).toBe('100+');
    });

    it('O07_AC3 done and dropped show recent cards with a way to see more in the List', () => {
        expect(seeAll('done')).toBe('/tasks?status=done&include_closed=true&sort=-updated_at');
        expect(seeAll('ready')).toBe('/tasks?status=ready');
    });
});
