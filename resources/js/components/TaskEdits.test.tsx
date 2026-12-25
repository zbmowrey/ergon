import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import TaskEdits, {
    ReasonBox,
    changedFields,
    Conflict,
    editText,
    FieldEditor,
    fieldText,
    sentVersion,
} from './TaskEdits';
import { fieldWords, localTime, timeWords } from '../lib/task';

// FT-h: the editors with data, with no tags or links (empty); refusals use TaskActions' Refusal.

const task = { key: 'ERG-7', title: 'Build the edits', status: 'inbox', version: 4, tags: ['ui'], goal: 'ship it' };
const editable = [
    { name: 'title', kind: 'text' as const },
    { name: 'priority', kind: 'choice' as const, options: ['urgent', 'high', 'normal', 'low'] },
    { name: 'goal', kind: 'markdown' as const },
];
const link = {
    id: 'l-1',
    kind: 'depends_on',
    inbound: false,
    note: null,
    other: { key: 'ERG-2', title: 'Base', status: 'done' },
};

describe('TaskEdits', () => {
    it('lists each editable field with its value and an Edit button', () => {
        const html = renderToStaticMarkup(
            <TaskEdits task={task} editable={editable} linkKinds={['depends_on', 'related_to']} links={[link]} />,
        );
        expect(html).toContain('Build the edits');
        expect(html).toContain('ship it');
        expect(html).toContain('aria-label="Edit Goal"');
        expect(html).toContain('aria-label="Edit Priority"');
        expect(html).toContain('action="/t/ERG-7/tags"');
        expect(html).toContain('ui');
        expect(html).toContain('action="/t/ERG-7/links"');
        expect(html).toContain('name="link" value="l-1"');
        expect(html).toContain('aria-label="Remove link to ERG-2"');
        expect(html).toContain('<option value="related_to">related_to</option>');
    });

    it('says none for empty values and no tags', () => {
        const html = renderToStaticMarkup(
            <TaskEdits task={{ ...task, tags: [], goal: null }} editable={editable} linkKinds={[]} links={[]} />,
        );
        expect(html).toContain('none');
        expect(fieldText(null)).toBe('');
        expect(fieldText(['a', 'b'])).toBe('a, b');
    });

    it('sends the version the editor opened on until a stale refusal', () => {
        // A live reload moved the page to version 5 while the editor was open on 4: still 4, refused.
        expect(sentVersion('4', '5', false)).toBe('4');
        // After the refusal the editor keeps the text and saving again sends the version now shown.
        expect(sentVersion('4', '5', true)).toBe('5');
        expect(sentVersion('', '5', false)).toBe('5');
    });

    it('shows a closed editor until Edit is pressed', () => {
        const html = renderToStaticMarkup(<FieldEditor taskKey="ERG-7" field={editable[0]} current="x" version="4" />);
        expect(html).not.toContain('action="/t/ERG-7/fields"');
        expect(html).toContain('Edit');
    });
});

describe('times and estimates (ERG-2370)', () => {
    const zone = 'America/New_York';
    const due = { name: 'due_at', kind: 'time' as const };

    it('shows a time in the instance zone and gives the input its local time', () => {
        expect(localTime('2026-07-01T21:00:00Z', zone)).toBe('2026-07-01T17:00');
        expect(localTime('2026-01-05T14:00:30Z', zone)).toBe('2026-01-05T09:00:30');
        expect(localTime('2026-01-05T05:00:00Z', zone)).toBe('2026-01-05T00:00');
        expect(localTime('no time', zone)).toBe('no time');
        expect(editText(due, '2026-07-01T21:00:00Z', zone)).toBe('2026-07-01T17:00');
        expect(editText(due, null, zone)).toBe('');
        expect(timeWords('', zone)).toBe('');
        expect(fieldWords('not_before', '2026-07-01T21:00:00Z', zone)).toBe('2026-07-01 17:00 (America/New_York)');
        expect(fieldWords('expected_minutes', 45, zone)).toBe('45');
    });

    it('lists them readably, named as in the facts', () => {
        const html = renderToStaticMarkup(
            <TaskEdits
                task={{ ...task, due_at: '2026-07-01T21:00:00Z', expected_minutes: 45 }}
                editable={[due, { name: 'expected_minutes', kind: 'number' }]}
                linkKinds={[]}
                links={[]}
                zone={zone}
            />,
        );
        expect(html).toContain('2026-07-01 17:00 (America/New_York)');
        expect(html).toContain('aria-label="Edit Due"');
        expect(html).toContain('aria-label="Edit Expected minutes"');
    });
});

describe('the conflict view (BG-2, W5-13)', () => {
    it('names the editor own field first, then the others the server named', () => {
        expect(changedFields('title,goal', 'goal')).toEqual(['goal', 'title']);
        expect(changedFields(undefined, 'goal')).toEqual(['goal']);
        expect(changedFields('', 'goal')).toEqual(['goal']);
    });

    it('shows field by field what changed beside the owner text', () => {
        const html = renderToStaticMarkup(
            <Conflict
                field="goal"
                changed={['goal', 'title']}
                opened="old goal"
                now="their goal"
                mine="my goal"
                nowOf={(n) => (n === 'title' ? 'New title' : '')}
            />,
        );
        expect(html.match(/data-testid="conflict-field"/g)).toHaveLength(2);
        expect(html).toContain('When you opened it: old goal');
        expect(html).toContain('Now: their goal');
        expect(html).toContain('Yours: my goal');
        expect(html).toContain('Now: New title');
    });
});

describe('ReasonBox', () => {
    it('O15_AC5 the field editor prompts for a reason and never requires one', () => {
        const html = renderToStaticMarkup(<ReasonBox id="edit-title-reason" />);
        expect(html).toContain('name="reason"');
        expect(html).toContain('Reason (optional, shown in the history)');
        expect(html).not.toContain('required');
    });
});
