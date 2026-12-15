import { describe, expect, it } from 'vite-plus/test';

import { periodSearch, spanWords, statTrend, tasksHref, trendWords, valueWords } from './flow';

const stat = (extra = {}) => ({
    n: 8,
    too_few: false,
    median_seconds: 3600,
    p85_seconds: 7200,
    keys: ['A-1'],
    ...extra,
});

describe('flow words', () => {
    it('words spans in the coarsest whole unit', () => {
        expect([30, 90, 5400, 200000].map(spanWords)).toEqual(['30 s', '2 min', '2 h', '2 d']);
    });

    it('says too few with the count instead of a value (O-20 criterion 4)', () => {
        expect(valueWords(stat({ n: 3, too_few: true }), 0)).toBe('too few (n = 3)');
        expect(valueWords(stat(), 3600)).toBe('1 h');
    });

    it('links a number to exactly its keys (O-20 criterion 3)', () => {
        expect(tasksHref(['ERG-1', 'ERG-22'])).toBe('/tasks?keys=ERG-1%2CERG-22');
    });

    it('compares with the previous period in words and a shape', () => {
        expect(trendWords(12, 10, 'more', 'fewer')).toBe('▲ 20% more');
        expect(trendWords(5, 10, 'more', 'fewer')).toBe('▼ 50% fewer');
        expect(trendWords(4, 4, 'more', 'fewer')).toBe('■ no change');
        expect(trendWords(0, 0, 'more', 'fewer')).toBe('■ no change');
        expect(trendWords(3, 0, 'more', 'fewer')).toBe('▲ new (none before)');
    });

    it('has no trend when either side has too few values', () => {
        const m = { id: 'cycle', label: 'Cycle time', stat: stat(), previous: stat({ too_few: true, n: 2 }) };
        expect(statTrend(m)).toBe('no trend (too few)');
        expect(statTrend({ ...m, previous: stat({ median_seconds: 1800 }) })).toBe('▲ 100% longer');
    });

    it('changes the period and keeps the filters', () => {
        expect(periodSearch('?lane=a&days=7', { days: '30', from: null })).toBe('?lane=a&days=30');
        expect(periodSearch('?from=2026-12-01&to=2026-12-05', { from: null, to: null, days: '90' })).toBe('?days=90');
    });
});
