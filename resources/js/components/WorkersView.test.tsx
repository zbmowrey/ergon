import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { Worker, WorkersPage } from '../lib/workers';
import WorkersView from './WorkersView';

const now = new Date('2026-12-15T12:00:00Z');
const w = (handle: string, group: Worker['group'], extra: Partial<Worker> = {}, lease?: string): Worker => ({
    handle,
    display_name: handle,
    agent_kind: 'claude-code',
    worker_label: null,
    last_seen_at: '2026-12-15T11:00:00Z',
    held: null,
    group,
    attempts: lease
        ? [
              {
                  id: handle + '-a',
                  task_key: 'ERG-7',
                  task_title: 'Fix it',
                  state: 'running',
                  lease_state: lease,
                  last_heartbeat_at: '2026-12-15T11:55:00Z',
                  progress_note: 'halfway',
                  nudge_count: 2,
              },
          ]
        : [],
    ...extra,
});
const page = (workers: Worker[], lanes: WorkersPage['lanes'] = [], problem = ''): WorkersPage => ({
    workers,
    lanes,
    problem,
});
const render = (p: WorkersPage) => renderToStaticMarkup(<WorkersView page={p} now={now} onHold={() => {}} />);

describe('WorkersView', () => {
    it('lists a worker with its attempt, lease in words, heartbeat, note and nudges', () => {
        const html = render(page([w('alpha', 'working', {}, 'live')]));
        expect(html).toContain('data-testid="group-working"');
        expect(html).toContain('href="/t/ERG-7"');
        expect(html).toContain('lease live');
        expect(html).toContain('heartbeat 5 min ago');
        expect(html).toContain('halfway');
        expect(html).toContain('2 nudges');
    });

    it('O18_AC4 says late or lease expired in words and does not put the holder under Working', () => {
        const html = render(page([w('b', 'stalled', {}, 'late'), w('c', 'stalled', {}, 'expired')]));
        expect(html).not.toContain('data-testid="group-working"');
        expect(html).toContain('data-testid="group-stalled"');
        expect(html).toContain('heartbeat late');
        expect(html).toContain('lease expired');
    });

    it('separates idle from not seen recently', () => {
        const html = render(page([w('i', 'idle'), w('n', 'not_seen')]));
        expect(html).toContain('Idle');
        expect(html).toContain('Not seen recently');
    });

    it('shows a held worker with its reason and an Unhold button; a free one gets Hold', () => {
        const held = w('h', 'idle', { held: { at: '2026-12-15T10:00:00Z', by: 'owner', reason: 'borrowed' } });
        const html = render(page([held, w('f', 'idle')]));
        expect(html).toContain('held: borrowed');
        expect(html).toContain('Unhold h');
        expect(html).toContain('Hold f');
    });

    it('marks a lane with eligible work and nothing open, and says No agents yet when empty', () => {
        const lane = {
            key: 'any',
            name: 'Any',
            eligible: 3,
            next: { key: 'ERG-9', title: 't' },
            open: 0,
            lease_states: {},
            nobody_pulling: true,
        };
        const busy = { ...lane, key: 'opus', name: 'Opus', open: 1, lease_states: { live: 1 }, nobody_pulling: false };
        const html = render(page([], [lane, busy]));
        expect(html).toContain('No agents yet.');
        expect(html.match(/waiting — nobody pulling/g)).toHaveLength(1);
        expect(html).toContain('1 live');
    });

    it('shows the sentence when the read was refused', () => {
        expect(render(page([], [], 'Not allowed.'))).toContain('Not allowed.');
    });
});
