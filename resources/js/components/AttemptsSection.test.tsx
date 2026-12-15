import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { Attempt } from '../lib/task';
import AttemptsSection, { openAttempt, standing } from './AttemptsSection';

// FT-h: the Attempts section (W5-08, O-05) with data and empty.

const base: Attempt = {
    id: 'a-1',
    number: 1,
    state: 'ended',
    outcome: 'expired',
    holder: 'worker-1',
    claimed_by: 'conductor',
    lane: 'opus',
    worker_label: 'alpha',
    model: 'opus',
    agent_kind: null,
    claimed_at: '2026-12-15T14:00:00Z',
    started_at: '2026-12-15T14:01:00Z',
    lease_expires_at: null,
    lease_state: 'stopped',
    last_heartbeat_at: null,
    heartbeat_count: 0,
    progress_note: null,
    progress_at: null,
    nudge_count: 0,
    ended_at: '2026-12-15T14:32:00Z',
    ended_by: null,
    end_note: null,
};
const running: Attempt = {
    ...base,
    id: 'a-2',
    number: 2,
    state: 'running',
    outcome: null,
    holder: 'worker-2',
    lease_state: 'late',
    last_heartbeat_at: '2026-12-15T15:10:00Z',
    progress_note: 'tests green',
    nudge_count: 1,
    ended_at: null,
    contract_snapshot: { goal: 'ship it' },
};
const done: Attempt = {
    ...base,
    id: 'a-3',
    number: 3,
    outcome: 'done',
    summary: 'Shipped the page.',
    verified: 'just test',
    changed: [{ repo: 'ergon', path: 'a.go', note: 'new' }, { path: 'b.go' }],
    commits: [{ sha: 'abcdef123456', url: 'https://example.com/c', title: 'feat' }, { sha: '1234567890' }],
    findings: ['one'],
    next: 'W5-09',
    end_note: 'done',
};

describe('AttemptsSection', () => {
    it('says so when nobody has claimed the task', () => {
        expect(renderToStaticMarkup(<AttemptsSection attempts={[]} />)).toContain('No attempts yet');
    });

    it('O05_AC3 shows an open attempt by its lease, heartbeat and progress, without a result', () => {
        const html = renderToStaticMarkup(<AttemptsSection attempts={[running, base]} />);
        expect(html.match(/data-testid="attempt"/g)).toHaveLength(2);
        expect(html).toContain('running · heartbeat late');
        expect(html).toContain('Last heartbeat: 2026-12-15 15:10 UTC');
        expect(html).toContain('Progress: tests green');
        expect(html).toContain('&quot;goal&quot;: &quot;ship it&quot;');
        expect(html).toContain('Lease expired at 2026-12-15 14:32 UTC; no result');
    });

    it('O05_AC2 shows a finished attempt with its full result', () => {
        const html = renderToStaticMarkup(<AttemptsSection attempts={[done]} />);
        expect(html).toContain('Shipped the page.');
        expect(html).toContain('ergon:a.go (new)');
        expect(html).toContain('href="https://example.com/c"');
        expect(html).toContain('1234567');
        expect(html).toContain('Next: W5-09');
        expect(html).toContain('none recorded');
    });

    it('O05_AC4 words each ending and finds the open attempt', () => {
        expect(standing({ ...base, outcome: 'cancelled' })).toContain('Cancelled at');
        expect(standing({ ...base, outcome: 'released' })).toContain('; no result');
        expect(standing({ ...base, outcome: 'released', summary: 'x', ended_at: null })).toBe('Released');
        expect(standing({ ...base, outcome: null, ended_at: null })).toBe('ended');
        expect(standing({ ...running, state: 'claimed', lease_state: 'live' })).toBe('claimed · lease live');
        expect(openAttempt([base, running])?.id).toBe('a-2');
        expect(openAttempt([base])).toBeUndefined();
    });
});
