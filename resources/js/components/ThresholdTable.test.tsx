import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import ThresholdTable, { type Threshold, type ThresholdSection, valueWords } from './ThresholdTable';

const row = (extra: Partial<Threshold> = {}): Threshold => ({
    key: 'lease.late_after_seconds',
    label: 'No heartbeat for',
    flag: 'heartbeat_late',
    level: 'stuck',
    unit: 'minutes',
    value: 10,
    default: 10,
    off_allowed: false,
    updated_at: null,
    ...extra,
});
const section = (items: Threshold[], problem = ''): ThresholdSection => ({ items, problem });
const render = (s: ThresholdSection) => renderToStaticMarkup(<ThresholdTable thresholds={s} />);

describe('ThresholdTable', () => {
    it('shows each threshold with its value, default, marker words and a labelled form', () => {
        const html = render(
            section([
                row({ value: 15 }),
                row({
                    key: 'flow.aging.inbox.slow_seconds',
                    label: 'Inbox: slow after',
                    flag: 'aging',
                    level: 'slow',
                    value: 0,
                    default: 2880,
                    off_allowed: true,
                }),
            ]),
        );
        expect(html.match(/data-testid="threshold-row"/g)).toHaveLength(2);
        expect(html).toContain('15 min');
        expect(html).toContain('Off');
        expect(html).toContain('2880 min');
        expect(html).toContain('■ stuck');
        expect(html).toContain('▲ slow');
        expect(html).toContain('for="value-lease-late_after_seconds"');
        expect(html).toContain('for="reason-flow-aging-inbox-slow_seconds"');
        expect(html).toContain('Save No heartbeat for');
        expect(html).toContain('0 turns it off.');
        expect(html).toContain('Whole minutes, at least 1.');
        expect(html).toContain('action="/settings"');
    });

    it('says when there is nothing to show', () => {
        const html = render(section([]));
        expect(html).toContain('No thresholds to show.');
        expect(html).not.toContain('threshold-row');
    });

    it('shows a refusal instead of rows', () => {
        const html = render(section([row()], 'forbidden: meta.describe needs the read capability'));
        expect(html).toContain('role="alert"');
        expect(html).toContain('forbidden: meta.describe');
        expect(html).not.toContain('threshold-row');
    });

    it('words each unit', () => {
        expect(valueWords({ unit: 'factor', off_allowed: false }, 1.5)).toBe('1.5 × estimate');
        expect(valueWords({ unit: 'attempts', off_allowed: false }, 2)).toBe('2 attempts');
        expect(valueWords({ unit: 'minutes', off_allowed: false }, 0)).toBe('0 min');
    });
});
