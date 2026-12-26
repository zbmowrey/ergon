import type { ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vite-plus/test';

import { LostAnswer, lostRefusal, QuestionList, typedIn } from './Answering';
import type { Question } from '../lib/questions';

// ERG-2324: a refused answer or withdrawal is tied to its text box, and its words stay on the page
// when the question's form is gone. Form is replaced by one that was just refused.

const errors: Record<string, string> = {};
vi.mock('@inertiajs/react', () => ({
    Form: ({ children }: { children: (slot: { errors: object; processing: boolean }) => ReactNode }) => (
        <form>{children({ errors, processing: false })}</form>
    ),
}));

const question: Question = {
    id: 'q1',
    key: 'Q-3',
    body: 'Which way?',
    options: null,
    recommendation: null,
    blocking: false,
    state: 'open',
    asked_by: 'worker-1',
    answer: null,
    chosen_option: null,
    answered_by: null,
    answered_at: null,
    withdrawn_note: null,
    created_at: '2026-12-15T09:00:00Z',
    closed_at: null,
    task: { key: 'ERG-9', title: 'Pick a way', status: 'needs_owner' },
};

const list = (refused: Record<string, string>) => {
    for (const k of Object.keys(errors)) delete errors[k];
    Object.assign(errors, refused);
    return renderToStaticMarkup(
        <QuestionList questions={{ items: [question], more: false, problem: '' }} back="waiting" showTask />,
    );
};

describe('a refused form', () => {
    it.each([
        ['answer_Q-3', 'answer-Q-3'],
        ['withdraw_Q-3', 'withdraw-note-Q-3'],
    ])('ties the words under %s to the box %s', (key, box) => {
        const html = list({ [key]: 'Say more.' });
        expect(html).toMatch(new RegExp(`<textarea id="${box}"[^>]* aria-describedby="${box}-error"`));
        expect(html).toContain(`<p id="${box}-error" role="alert"`);
        expect(html.match(/aria-describedby/g)).toHaveLength(1);
        expect(html).toMatch(new RegExp(`<textarea id="${box}"[^>]* aria-invalid="true"`));
        expect(html.match(/aria-invalid/g)).toHaveLength(1);
    });

    it('describes no box by a refusal that is not there', () => {
        expect(list({})).not.toMatch(/aria-describedby|aria-invalid/);
    });
});

describe('lostRefusal', () => {
    const said = 'That question is closed.';

    it('keeps the words, with the question they are about, when its form is gone', () => {
        expect(lostRefusal({ 'answer_Q-3': said }, [])).toBe('Q-3: ' + said);
        expect(lostRefusal({ 'withdraw_Q-3': said }, [{ ...question, state: 'answered' }])).toBe('Q-3: ' + said);
    });

    it('leaves them to the form while the question is open, and leaves other refusals alone', () => {
        expect(lostRefusal({ 'answer_Q-3': 'Say more.' }, [question])).toBe('');
        expect(lostRefusal({ 'review_ERG-9': 'Say why.', back: 'x' }, [])).toBe('');
    });
});

// ERG-2510: what was typed stays beside the kept refusal, which says how the question was closed.
describe('a form whose question was closed in between', () => {
    const typed = 'Left, <b>not</b> right.';
    const answered = 'The question is answered. Answered by ada at 2026-12-15 09:30 UTC.';
    const withdrawn = 'The question is closed already. Withdrawn at 2026-12-15 09:30 UTC: <i>Moot</i>.';

    it.each([
        ['answer', { answer: typed, back: 'waiting' }, answered],
        ['answer', { answer: typed, back: 'waiting' }, withdrawn],
        ['withdraw', { note: typed, back: 'task' }, answered],
        ['withdraw', { note: typed, back: 'task' }, withdrawn],
    ])('%s: shows the typed text, escaped, and how it was closed', (form, data, said) => {
        const text = lostRefusal({ [`${form}_Q-3`]: said }, []);
        const html = renderToStaticMarkup(<LostAnswer text={text} typed={typedIn(data)} />);
        expect(html).toContain('Left, &lt;b&gt;not&lt;/b&gt; right.</textarea>');
        expect(html).toMatch(/<textarea[^>]* readOnly=""/i);
        expect(html).toContain(said.replace(/</g, '&lt;').replace(/>/g, '&gt;'));
        expect(html).not.toMatch(/<b>|<i>/);
    });

    it('shows no box when nothing was typed, and nothing without a refusal', () => {
        expect(renderToStaticMarkup(<LostAnswer text="Q-3: closed." typed="" />)).not.toContain('<textarea');
        expect(renderToStaticMarkup(<LostAnswer text="" typed={typed} />)).toBe('');
        expect([typedIn(undefined), typedIn({ decision: 'accept' }), typedIn({ answer: 3 })]).toEqual(['', '', '']);
    });

    it('says on the closed question itself when it was closed', () => {
        const closed: Question[] = [
            {
                ...question,
                state: 'answered',
                answer: 'Left.',
                answered_by: 'ada',
                answered_at: '2026-12-15T09:30:12Z',
            },
            { ...question, id: 'q2', state: 'withdrawn', withdrawn_note: 'Moot.', closed_at: '2026-12-15T09:45:00Z' },
        ];
        const html = renderToStaticMarkup(
            <QuestionList questions={{ items: closed, more: false, problem: '' }} back="task" showTask={false} />,
        );
        expect(html).toContain('<time dateTime="2026-12-15T09:30:12Z">2026-12-15 09:30 UTC</time>');
        expect(html).toContain('<time dateTime="2026-12-15T09:45:00Z">2026-12-15 09:45 UTC</time>');
    });
});
