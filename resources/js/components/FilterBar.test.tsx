import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import FilterBar from './FilterBar';

const render = (filters: Record<string, string>) =>
    renderToStaticMarkup(<FilterBar filters={filters} lanes={['any']} tags={['ui']} onChange={() => {}} />);

describe('FilterBar', () => {
    it('O01_AC4 offers to clear the filters that leave the List empty: each one, or all', () => {
        const html = render({ tag: 'ui', priority: 'low' });
        expect(html).toContain('aria-label="Remove Priority: low"');
        expect(html).toContain('aria-label="Remove Tag: ui"');
        expect(html).toContain('Clear all');
        expect(render({})).not.toContain('Clear all');
    });
});
