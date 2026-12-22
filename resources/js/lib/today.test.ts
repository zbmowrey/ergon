import { describe, expect, it } from 'vite-plus/test';

import { clockIn, dayWords, forWords, todayHref, totalWords, waitWords, type WaitingRow, workerWords } from './today';

const row = (extra: Partial<WaitingRow>): WaitingRow => ({
    key: 'ERG-1',
    title: 't',
    status: 'blocked',
    priority: 'normal',
    project: null,
    lane: null,
    reason: null,
    note: null,
    blocked_on: null,
    questions: [],
    since: '2026-12-22T12:00:00Z',
    ...extra,
});

describe('today', () => {
    it('never gives a list it could not read a number', () => {
        expect(totalWords({ items: [], total: 0, more: false, problem: 'forbidden' })).toBe('unavailable');
        expect(totalWords({ items: [], total: 0, more: false, problem: '' })).toBe('0');
        expect(totalWords({ items: [], total: 200, more: true, problem: '' })).toBe('200+');
    });

    it('says why a task waits', () => {
        expect(waitWords(row({ blocked_on: 'the vendor' }))).toBe('waits for the vendor');
        expect(waitWords(row({ status: 'needs_owner', reason: 'approval' }))).toBe('needs your approval');
        expect(waitWords(row({ status: 'needs_owner', reason: 'question', questions: ['Q-1'] }))).toBe(
            'needs you · open question Q-1',
        );
        expect(waitWords(row({ status: 'in_progress', questions: ['Q-1', 'Q-2'] }))).toBe('open question Q-1, Q-2');
    });

    it('says when no model was recorded instead of guessing one', () => {
        expect(workerWords({ holder: 'a', worker_label: 'w1', model: 'opus' })).toBe('a · w1 · opus');
        expect(workerWords({ holder: 'a', worker_label: null, model: null })).toBe('a · model not recorded');
    });

    it('reads clock and day in the zone of the page', () => {
        expect(clockIn('2026-12-22T03:30:00Z', 'America/New_York')).toBe('22:30');
        expect(dayWords('2026-12-21')).toBe('Monday, December 21, 2026');
        expect(forWords('2026-12-22T12:00:00Z', new Date('2026-12-22T12:00:30Z'))).toBe('under a minute');
    });

    it('leaves today out of the address, so an open page moves to the next day', () => {
        expect(todayHref('', '')).toBe('/today');
        expect(todayHref('2026-12-21', 'America/New_York')).toBe('/today?date=2026-12-21&zone=America%2FNew_York');
    });
});
