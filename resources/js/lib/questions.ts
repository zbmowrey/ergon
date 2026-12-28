/** Workers' questions as the pages list them (W5-09): question.list's fields and the task's key, title and status. */

export interface QuestionOption {
    key: string;
    label: string;
    detail: string | null;
}

export interface Question {
    id: string;
    key: string;
    body: string;
    options: QuestionOption[] | null;
    recommendation: string | null;
    blocking: boolean;
    state: 'open' | 'answered' | 'withdrawn';
    asked_by: string;
    answer: string | null;
    chosen_option: string | null;
    answered_by: string | null;
    answered_at: string | null;
    withdrawn_note: string | null;
    created_at: string;
    closed_at: string | null;
    task: { key: string; version?: number; title: string; status: string };
    /** The asker's mark, or an approval, which always counts as risky (02#11.1). */
    risky?: boolean;
    /** True when an answer needs the owner's passkey. */
    passkey?: boolean;
}

/** A list of questions: rows, whether more wait than it shows, and a refusal's words. */
export interface Questions {
    items: Question[];
    more: boolean;
    problem: string;
}
