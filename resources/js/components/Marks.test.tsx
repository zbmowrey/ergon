import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { HoldMark, PriorityMark, StatusMark } from './Marks';
import NotLive from './NotLive';

describe('Marks', () => {
    it('S30_AC3 tells each marker apart by a word as well as its colour', () => {
        expect(renderToStaticMarkup(<StatusMark status="blocked" reason="attempt_failed" />)).toContain(
            'Blocked · attempt_failed',
        );
        expect(renderToStaticMarkup(<StatusMark status="in_progress" />)).toContain('In progress');
        expect(renderToStaticMarkup(<PriorityMark priority="urgent" />)).toContain('>urgent<');
        expect(renderToStaticMarkup(<HoldMark holder="worker-1" state="late" />)).toContain(
            'worker-1 · heartbeat late',
        );
        expect(renderToStaticMarkup(<NotLive />)).toContain('<strong>Not live.</strong>');
    });
});
