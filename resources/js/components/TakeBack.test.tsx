import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { Attempt } from '../lib/task';
import TakeBack from './TakeBack';

const open = { id: 'a1', number: 1, state: 'running', holder: 'worker-2', lease_state: 'live' } as Attempt;

describe('TakeBack', () => {
    it('O17_AC1 O17_AC2 offers release and stop with a required reason on a held task', () => {
        const html = renderToStaticMarkup(<TakeBack taskKey="ERG-7" status="in_progress" attempts={[open]} />);
        expect(html).toContain('action="/t/ERG-7/takeback"');
        expect(html).toContain('value="release"');
        expect(html).toContain('value="stop"');
        expect(html).toMatch(/<textarea[^>]*required/);
        expect(html).toContain('worker-2');
    });

    it('offers nothing on a task nobody holds', () => {
        expect(renderToStaticMarkup(<TakeBack taskKey="ERG-7" status="ready" attempts={[]} />)).toBe('');
        expect(renderToStaticMarkup(<TakeBack taskKey="ERG-7" status="claimed" attempts={[]} />)).toBe('');
    });
});
