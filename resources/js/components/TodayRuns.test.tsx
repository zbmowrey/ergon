import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { RunRow, TodayRunsData, TodaySection } from '../lib/today';
import TodayRuns from './TodayRuns';

const asOf = new Date('2026-12-22T17:00:00Z');
const today = { date: '2026-12-22', zone: 'America/New_York', is_today: true, previous: '2026-12-21', next: '' };
const run = (extra: Partial<RunRow> = {}): RunRow => ({
    id: 'a',
    job: 'sample-job',
    title: 'Sample title',
    model: 'opus',
    state: 'running',
    outcome: null,
    started_at: '2026-12-22T16:20:00Z',
    ended_at: null,
    last_reported_at: '2026-12-22T16:55:00Z',
    ...extra,
});
const list = (items: RunRow[], extra: Partial<TodaySection<RunRow>> = {}): TodaySection<RunRow> => ({
    items,
    total: items.length,
    more: false,
    problem: '',
    ...extra,
});
const data = (extra: Partial<TodayRunsData> = {}): TodayRunsData => ({
    open: list([]),
    ended: list([]),
    ended_states: {},
    last_report_at: '2026-12-22T16:55:00Z',
    ...extra,
});
const render = (runs: TodayRunsData, day = today) =>
    renderToStaticMarkup(<TodayRuns runs={runs} day={day} asOf={asOf} />);

describe('TodayRuns', () => {
    it('shows open and ended jobs with state, model, outcome and the end in the zone of the page', () => {
        const ended = { state: 'failed', ended_at: '2026-12-22T16:32:00Z', outcome: 'No space left', model: null };
        const html = render(
            data({
                open: list([run(), run({ id: 'b', state: 'waiting' })]),
                ended: list([run({ id: 'c', ...ended })]),
                ended_states: { failed: 1, succeeded: 60 },
            }),
        );
        expect(html).toContain('1 running · 1 needs somebody · 60 succeeded · 1 failed');
        expect(html).toContain('Last report 5 min ago.');
        expect(html).toContain('for 40 min');
        expect(html).toContain('ended 11:32');
        expect(html).toContain('ran 12 min');
        expect(html).toContain('No space left');
        expect(html).toContain('model not recorded');
        expect(html).toContain('A job that is due but has not started is not reported.');
    });

    it('does not call a job running once its reports stopped, and says the feed may be disconnected', () => {
        const old = '2026-12-22T16:15:00Z';
        const html = render(data({ open: list([run({ last_reported_at: old })]), last_report_at: old }));
        expect(html).toContain('data-testid="runs-counts">1 silent<');
        expect(html).toContain('No report for 45 min: may have stopped');
        expect(html).toContain('The feed may be disconnected');
        const onTime = render(data({ open: list([run({ last_reported_at: '2026-12-22T16:30:00Z' })]) }));
        expect(onTime).not.toContain('may have stopped');
    });

    it('keeps a silent job that waits for somebody among the waiting ones, counted once', () => {
        const late = { last_reported_at: '2026-12-22T16:15:00Z' };
        const waiting = run({ id: 'b', state: 'waiting', ...late });
        const alone = render(data({ open: list([waiting]) }));
        expect(alone).toContain('data-testid="runs-counts">1 needs somebody (1 also silent)<');
        expect(alone).toContain('No report for 45 min: may have stopped');
        const mixed = render(
            data({ open: list([run(), waiting, run({ id: 'c', state: 'waiting' }), run({ id: 'd', ...late })]) }),
        );
        expect(mixed).toContain('>1 running · 2 needs somebody (1 also silent) · 1 silent<');
    });

    it('tells no jobs from no feed, and an idle scheduler from neither', () => {
        const none = render(data());
        expect(none).toContain('No open job is reported.');
        expect(none).toContain('No job is reported to have ended on this day.');
        expect(none).not.toContain('disconnected');
        const never = render(data({ last_report_at: null }));
        expect(never).toContain('No scheduler has ever reported to Ergon');
        expect(never).toContain('No reports yet.');
        expect(render(data({ last_report_at: '2026-12-22T09:00:00Z' }))).toContain(
            'Last report 8 h ago. With no job open, that does not tell an idle scheduler from a stopped one.',
        );
    });

    it('says unavailable, not none, for a list it could not read', () => {
        const refused = list([], { problem: 'forbidden: no' });
        const html = render(data({ open: refused, ended: refused, last_report_at: null }));
        expect(html).toContain('open jobs unavailable · ended jobs unavailable');
        expect(html).toContain('The time of the last report is unavailable.');
        expect(html).not.toContain('No reports yet.');
        expect(html).not.toContain('No scheduler has ever');
    });

    it('shows only what ended on a past day', () => {
        const day = { ...today, date: '2026-12-20', is_today: false, next: '2026-12-21' };
        const html = render(data({ open: null, last_report_at: '2026-12-20T12:00:00Z' }), day);
        expect(html).toContain('Ended on this day');
        expect(html).not.toContain('Open now');
        expect(html).toContain('Last report 2 d ago. These');
    });

    it('shows an unknown state as it is, and that more are open than listed', () => {
        const html = render(data({ open: list([run({ state: 'paused' })], { more: true }) }));
        expect(html).toContain('paused');
        expect(html).toContain('more open');
        expect(html).toContain('More not listed.');
    });
});
