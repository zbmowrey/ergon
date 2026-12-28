import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vite-plus/test';

import { type Question, QuestionList, type Questions, ReviewForm } from './Answering';

// FT-h: questions with data (open and answered), empty, and a refusal; the review form.

const question = (extra: Partial<Question> = {}): Question => ({
    id: 'q1',
    key: 'Q-3',
    body: 'Which way?',
    options: [
        { key: 'a', label: 'Left', detail: null },
        { key: 'b', label: 'Right', detail: 'the long way' },
    ],
    recommendation: 'a',
    blocking: true,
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
    ...extra,
});
const list = (items: Question[], extra: Partial<Questions> = {}): Questions => ({
    items,
    more: false,
    problem: '',
    ...extra,
});

describe('QuestionList', () => {
    it('sends the reviewed task version for risky answers on both pages', () => {
        const task = { ...question().task, version: 7 };
        const questions = list([question({ risky: true, task })]);
        const waiting = renderToStaticMarkup(<QuestionList questions={questions} back="waiting" showTask />);
        const page = renderToStaticMarkup(
            <QuestionList questions={questions} back="task" taskVersion={5} showTask={false} />,
        );
        expect(waiting).toContain('name="version" value="7"');
        expect(page).toContain('name="version" value="5"');
    });

    it('O10_AC2 shows an open question with its options, an answer box and its task', () => {
        const html = renderToStaticMarkup(
            <QuestionList questions={list([question()], { more: true })} back="waiting" showTask />,
        );
        expect(html).toContain('action="/questions/Q-3/answer"');
        expect(html).toContain('name="chosen_option" value="b"');
        expect(html).toContain('the long way');
        expect(html).toContain('Recommends: a');
        expect(html).toContain('<label for="answer-Q-3"');
        expect(html).toContain('href="/t/ERG-9"');
        expect(html).toContain('name="back" value="waiting"');
        expect(html).toContain('Answer Q-3');
        expect(html).toContain('action="/questions/Q-3/withdraw"');
        expect(html).toContain('<label for="withdraw-note-Q-3"');
        expect(html).toContain('More wait than this page shows.');
    });

    it('shows an answered question without a form, and leaves the task out on its own page', () => {
        const html = renderToStaticMarkup(
            <QuestionList
                questions={list([
                    question({ state: 'answered', answer: 'Go left.', chosen_option: 'a', answered_by: 'owner' }),
                ])}
                back="task"
                showTask={false}
            />,
        );
        expect(html).toContain('Answer (a) by owner: Go left.');
        expect(html).not.toContain('/answer"');
        expect(html).not.toContain('/withdraw"');
        expect(html).not.toContain('href="/t/ERG-9"');
    });

    it('shows a withdrawn question with its note and no form', () => {
        const html = renderToStaticMarkup(
            <QuestionList
                questions={list([question({ state: 'withdrawn', withdrawn_note: 'Settled in the plan.' })])}
                back="task"
                showTask={false}
            />,
        );
        expect(html).toContain('Withdrawn: Settled in the plan.');
        expect(html).not.toContain('<form');
    });

    it('says when nothing waits, and shows a refusal instead of rows', () => {
        expect(renderToStaticMarkup(<QuestionList questions={list([])} back="waiting" showTask />)).toContain(
            'No worker waits on an answer.',
        );
        const html = renderToStaticMarkup(
            <QuestionList questions={list([question()], { problem: 'forbidden.' })} back="task" showTask={false} />,
        );
        expect(html).toContain('role="alert"');
        expect(html).not.toContain('question-row');
    });
});

describe('ReviewForm', () => {
    it('posts accept or request changes with a note', () => {
        const html = renderToStaticMarkup(<ReviewForm taskKey="ERG-4" back="task" />);
        expect(html).toContain('action="/t/ERG-4/review"');
        expect(html).toContain('name="decision" value="accept"');
        expect(html).toContain('<label for="review-note-ERG-4"');
        expect(html).toContain('Accept ERG-4');
        expect(html).toContain('Request changes on ERG-4');
    });
});
