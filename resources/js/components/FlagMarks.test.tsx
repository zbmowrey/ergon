import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import FlagMarks from './FlagMarks';

const stuck = {
    code: 'heartbeat_late',
    level: 'stuck',
    since: '2026-12-15T11:00:00Z',
    message: 'no heartbeat for 14 min',
};
const slow = {
    code: 'aging',
    level: 'slow',
    since: '2026-12-15T11:00:00Z',
    message: 'in progress 3 h (default threshold)',
};

describe('FlagMarks', () => {
    it('O08_AC6 shows a shape and a word, and the sentence on hover', () => {
        const html = renderToStaticMarkup(<FlagMarks flags={[slow, stuck]} />);
        expect(html).toContain('▲');
        expect(html).toContain('Stuck');
        expect(html).toContain('title="no heartbeat for 14 min"');
        expect(html.indexOf('Stuck')).toBeLessThan(html.indexOf('Slow'));
    });

    it('O09_AC1 the task page says the sentence in the page', () => {
        const html = renderToStaticMarkup(<FlagMarks flags={[slow]} detail />);
        expect(html).toContain('◆');
        expect(html).toContain('Slow · in progress 3 h (default threshold)');
    });

    it('shows nothing for a task with no flags', () => {
        expect(renderToStaticMarkup(<FlagMarks flags={[]} />)).toBe('');
        expect(renderToStaticMarkup(<FlagMarks />)).toBe('');
    });
});
