import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { SavedView } from '../lib/views';
import ViewsMenu from './ViewsMenu';

const v = (o: Partial<SavedView>): SavedView => ({
    id: '1',
    slug: 'a',
    name: 'A',
    kind: 'list',
    query: 'tag=x',
    position: 0,
    is_default: false,
    builtin: false,
    version: 1,
    ...o,
});
const views = [v({ is_default: true }), v({ id: '2', slug: 'b', name: 'B', position: 1, builtin: true })];
const render = (search: string, errors: Record<string, string> = {}, pathname = '/tasks') =>
    renderToStaticMarkup(
        <ViewsMenu views={views} pathname={pathname} search={search} errors={errors} post={() => undefined} />,
    );

describe('ViewsMenu', () => {
    it('O12_AC3 lists the views in menu order with the default in words and links to /views/<slug>', () => {
        const html = render('');
        expect(html).toContain('href="/views/a"');
        expect(html).toContain('A (default)');
        expect(html.indexOf('>A')).toBeLessThan(html.indexOf('>B'));
        expect(html).toContain('Make B default');
        expect(html).not.toContain('Make A default');
        expect(html).toContain('Hide B');
        expect(html).toContain('Delete A');
    });

    it('O12_AC1 marks the opened view modified and offers Save only then', () => {
        expect(render('?tag=x&v=a')).not.toContain('modified');
        expect(render('?tag=x&v=a')).not.toContain('Save A');
        const html = render('?tag=y&v=a');
        expect(html).toContain('(modified)');
        expect(html).toContain('Save A');
        expect(html).toContain('Save as');
    });

    it('O12_AC1 never offers Save on a built-in view, and no form on a page a view cannot be saved from', () => {
        expect(render('?tag=y&v=b')).not.toContain('Save B');
        expect(render('', {}, '/settings')).not.toContain('Save as');
    });

    it('O12_AC4 shows a refusal in words', () => {
        expect(render('', { name: 'A view named A already exists.' })).toContain('A view named A already exists.');
    });
});
