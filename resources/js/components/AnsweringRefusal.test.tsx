import type { ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vite-plus/test';

import { lostRefusal, QuestionList } from './Answering';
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
    withdrawn_note: null,
    created_at: '2026-12-15T09:00:00Z',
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
    });

    it('describes no box by a refusal that is not there', () => {
        expect(list({})).not.toContain('aria-describedby');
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
