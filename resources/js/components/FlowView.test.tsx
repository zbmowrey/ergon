import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import type { FlowPage, Stat } from '../lib/flow';
import FlowView from './FlowView';

const stat = (extra: Partial<Stat> = {}): Stat => ({
    n: 6,
    too_few: false,
    median_seconds: 7200,
    p85_seconds: 90000,
    keys: ['E-1', 'E-2'],
    ...extra,
});
const page = (extra: Partial<FlowPage> = {}): FlowPage => ({
    period: { first: '2026-12-09', last: '2026-12-15', days: 7 },
    done: { id: 'done', n: 3, keys: ['E-1', 'E-2', 'E-3'] },
    previous_done: 2,
    days: [
        { date: '2026-12-09', done: { id: 'done', n: 2, keys: ['E-1', 'E-2'] }, wip: { id: 'wip', n: 0, keys: [] } },
        { date: '2026-12-10', done: { id: 'done', n: 1, keys: ['E-3'] }, wip: { id: 'wip', n: 1, keys: ['E-4'] } },
    ],
    measures: [
        { id: 'lead', label: 'Lead time', stat: stat(), previous: stat({ median_seconds: 3600 }) },
        { id: 'cycle', label: 'Cycle time', stat: stat({ n: 3, too_few: true }), previous: stat() },
        { id: 'wait', label: 'Wait before work', stat: stat(), previous: stat() },
    ],
    wip_now: [{ id: 'in_progress', n: 1, keys: ['E-4'] }],
    active_wip: 1,
    in_status: [{ id: 'ready', label: 'ready', stat: stat(), previous: stat() }],
    flags: [{ id: 'aging', n: 2, keys: ['E-4', 'E-5'] }],
    problem: '',
    ...extra,
});
const render = (p: FlowPage, search = '') => renderToStaticMarkup(<FlowView flow={p} search={search} />);

describe('FlowView', () => {
    it('O20_AC1 shows throughput per day, each number linked to its tasks (O-20 criteria 1 and 3)', () => {
        const html = render(page());
        expect(html.match(/data-testid="day-row"/g)).toHaveLength(2);
        expect(html).toContain('3 done');
        expect(html).toContain('href="/tasks?keys=E-1%2CE-2%2CE-3"');
        expect(html).toContain('href="/tasks?keys=E-3"');
        expect(html).toContain('▲ 50% more');
    });

    it('O20_AC1 shows median and 85th percentile with the count, and too few instead of a value (O-20 criterion 4)', () => {
        const html = render(page());
        expect(html).toContain('2 h');
        expect(html).toContain('25 h');
        expect(html).toContain('too few (n = 3)');
        expect(html).toContain('n = 6');
        expect(html).toContain('no trend (too few)');
        expect(html).toContain('▲ 100% longer');
    });

    it('O20_AC1 shows work in progress now by status, time in status and the counts by flag, each linked', () => {
        const html = render(page());
        expect(html).toContain('In progress');
        expect(html).toContain('Ready');
        expect(html).toContain('aging');
        expect(html).toContain('href="/tasks?keys=E-4%2CE-5"');
    });

    it('offers 7, 30 and 90 days and a range, keeping the filters (O-20 criterion 2)', () => {
        const html = render(page(), '?lane=build&days=7');
        expect(html).toContain('href="/flow?lane=build&amp;days=30"');
        expect(html).toContain('href="/flow?lane=build&amp;days=90"');
        expect(html).toContain('type="hidden" name="lane" value="build"');
        expect(html).toContain('name="from"');
        expect(html).toContain('name="to"');
        expect(html).toContain('aria-current="page"');
    });

    it('says when nothing was counted instead of linking an empty List', () => {
        const html = render(page({ done: { id: 'done', n: 0, keys: [] }, in_status: [], flags: [], wip_now: [] }));
        expect(html).toContain('No stay in a status ended in this period.');
        expect(html).toContain('Nothing open.');
        expect(html).toContain('No flag is set.');
    });

    it('shows a refusal or an unreadable address as a sentence', () => {
        const html = render(page({ problem: 'a range is 1 to 366 days.' }));
        expect(html).toContain('role="alert"');
        expect(html).toContain('a range is 1 to 366 days.');
        expect(html).not.toContain('day-row');
    });
});
