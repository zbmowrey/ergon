import { describe, expect, it } from 'vite-plus/test';

import { grouped, leaseSummary, sinceWords, type Worker, workingCount } from './workers';

const worker = (handle: string, group: Worker['group'], lease: string | null): Worker => ({
    handle,
    display_name: handle,
    agent_kind: 'claude-code',
    worker_label: null,
    last_seen_at: null,
    held: null,
    group,
    attempts: lease
        ? [
              {
                  id: handle,
                  task_key: 'ERG-1',
                  task_title: 't',
                  state: 'running',
                  lease_state: lease,
                  last_heartbeat_at: null,
                  progress_note: null,
                  nudge_count: 0,
              },
          ]
        : [],
});

describe('workers', () => {
    it('counts only a live lease as working', () => {
        const ws = [worker('a', 'working', 'live'), worker('b', 'stalled', 'late'), worker('c', 'stalled', 'expired')];
        expect(workingCount(ws)).toBe(1);
    });

    it('groups in order and leaves out an empty group', () => {
        const ws = [worker('a', 'not_seen', null), worker('b', 'working', 'live')];
        expect(grouped(ws).map((g) => g.id)).toEqual(['working', 'not_seen']);
    });

    it('words a time and a lane summary', () => {
        const now = new Date('2026-12-15T12:00:00Z');
        expect(sinceWords('2026-12-15T11:57:00Z', now)).toBe('3 min ago');
        expect(sinceWords(null, now)).toBe('never');
        expect(leaseSummary({ live: 2, late: 1, expired: 0 })).toBe('2 live, 1 late');
        expect(leaseSummary({})).toBe('none');
    });
});
