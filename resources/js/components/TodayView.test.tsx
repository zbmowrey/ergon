import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { ActiveRow, DoneRow, TodayPage, TodaySection } from '../lib/today';
import TodayView from './TodayView';

const now = new Date('2026-12-22T17:00:00Z');
const task = { key: 'ERG-7', title: 'Fix it', priority: 'normal', project: 'demo', lane: 'any' };
const section = <T,>(items: T[], extra: Partial<TodaySection<T>> = {}): TodaySection<T> => ({
    items,
    total: items.length,
    more: false,
    problem: '',
    ...extra,
});
const finished: DoneRow = {
    ...task,
    status: 'done',
    closed_at: '2026-12-22T16:05:00Z',
    attempts: 2,
    result: { outcome: 'done', summary: 'It works', holder: 'alpha', worker_label: 'w1', model: 'opus' },
};
const attempt: ActiveRow = {
    ...task,
    key: 'ERG-8',
    status: 'in_progress',
    holder: 'beta',
    worker_label: null,
    model: null,
    state: 'running',
    lease_state: 'live',
    number: 1,
    claimed_at: '2026-12-22T16:20:00Z',
    last_heartbeat_at: '2026-12-22T16:55:00Z',
    progress_note: 'halfway',
};
const page = (extra: Partial<TodayPage> = {}): TodayPage => ({
    day: { date: '2026-12-22', zone: 'America/New_York', is_today: true, previous: '2026-12-21', next: '' },
    as_of: '2026-12-22T17:00:00Z',
    done: section([finished]),
    dropped: 0,
    active: section([attempt]),
    waiting: section([]),
    asked: section([]),
    next: section([]),
    runs: { open: section([]), ended: section([]), ended_states: {}, last_report_at: null },
    problem: '',
    ...extra,
});
const render = (p: TodayPage, zone = '', browserZone = 'America/New_York') =>
    renderToStaticMarkup(<TodayView page={p} now={now} zone={zone} browserZone={browserZone} />);

describe('TodayView', () => {
    it('lists what finished with its result, and when it was read', () => {
        const html = render(page());
        expect(html).toContain('America/New_York · read at 12:00');
        expect(html).toContain('href="/t/ERG-7"');
        expect(html).toContain('It works');
        expect(html).toContain('alpha · w1 · opus · 2 attempts');
        expect(html).toContain('11:05');
        const byHand = render(page({ done: section([{ ...finished, result: null }]) }));
        expect(byHand).toContain('Closed without a worker’s result');
    });

    it('shows a worker with its elapsed time, and does not count an expired lease as working', () => {
        const html = render(page());
        expect(html).toContain('for 40 min');
        expect(html).toContain('beta · model not recorded');
        expect(html).toContain('heartbeat 5 min ago');
        expect(html).toContain('Working</dt><dd class="text-xl font-semibold">1<');
        const lost = render(page({ active: section([{ ...attempt, lease_state: 'expired' }]) }));
        expect(lost).toContain('Working</dt><dd class="text-xl font-semibold">0<');
        expect(lost).toContain('may have stopped');
    });

    it('says unavailable, not none, for a list it could not read', () => {
        const html = render(
            page({ next: section([], { problem: 'forbidden: no' }), done: section([], { problem: 'no' }) }),
        );
        expect(html).toContain('forbidden: no');
        expect(html).toContain('unavailable');
        expect(html).not.toContain('Nothing finished on this day.');
    });

    it('says a day is empty, and what it leaves out', () => {
        const html = render(page({ done: section([]), active: section([]) }));
        expect(html).toContain('Nothing finished on this day.');
        expect(html).toContain('No worker holds a task.');
        expect(html).toContain('The totals count tasks only, never scheduled jobs.');
    });

    it('shows only what a past day finished, with the way back to today', () => {
        const day = { date: '2026-12-20', zone: 'UTC', is_today: false, previous: '2026-12-19', next: '2026-12-21' };
        const html = render(page({ day, active: null, waiting: null, asked: null, next: null }), 'UTC');
        expect(html).not.toContain('Active work');
        expect(html).toContain('href="/today?date=2026-12-21&amp;zone=UTC"');
        expect(html).toContain('href="/today?zone=UTC"');
        expect(html).toContain('Use America/New_York');
    });

    it('keeps a question on a moving task apart from what waits', () => {
        const row = { ...task, status: 'in_progress', reason: null, note: null, blocked_on: null, questions: ['Q-3'] };
        const html = render(page({ asked: section([{ ...row, since: '2026-12-22T16:00:00Z' }]) }));
        expect(html).toContain('Waiting or blocked</dt><dd class="text-xl font-semibold">0<');
        expect(html).toContain('Open questions on other tasks');
        expect(html).toContain('open question Q-3');
        expect(render(page())).not.toContain('Open questions on other tasks');
    });

    it('says how many finished tasks it does not list', () => {
        expect(render(page({ done: section([finished], { total: 51 }) }))).toContain('50 more not listed.');
    });

    it('shows only the sentence when the address could not be read', () => {
        const html = render(page({ problem: 'date is a day.' }));
        expect(html).toContain('date is a day.');
        expect(html).not.toContain('Done');
    });
});
