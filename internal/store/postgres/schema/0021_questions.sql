-- Questions (docs/02-domain-model.md section 11): what a Consumer or Producer needs the owner to
-- decide. A question is never deleted; answering or withdrawing it closes it, and a revision of the
-- answer replaces it while the events keep the earlier one (Q-6). The number is the instance's one
-- sequence of questions, never reused (RF-09); the key Q-<number> is not stored. options is a JSON
-- array of {key, label, detail}, or JSON null when there are none (W4-06b). Enums are text with a
-- check (AR-13); the limits of 02#18 are checked here as well as in the core.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '60s';

CREATE SEQUENCE question_number AS bigint;

CREATE TABLE questions (
    id uuid PRIMARY KEY,
    number bigint NOT NULL UNIQUE CHECK (number > 0),
    task_id uuid NOT NULL REFERENCES tasks (id),
    attempt_id uuid REFERENCES attempts (id),
    asked_by uuid NOT NULL REFERENCES actors (id),
    body text NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 65536),
    options jsonb NOT NULL CHECK (jsonb_typeof(options) IN ('null', 'array')),
    recommendation text CHECK (octet_length(recommendation) <= 65536),
    blocking boolean NOT NULL,
    state text NOT NULL CHECK (state IN ('open', 'answered', 'withdrawn')),
    answer text CHECK (octet_length(answer) <= 65536),
    chosen_option text CHECK (char_length(chosen_option) <= 500),
    answered_by uuid REFERENCES actors (id),
    answered_on_behalf_of uuid REFERENCES actors (id),
    answered_at timestamptz,
    answer_revision bigint NOT NULL CHECK (answer_revision >= 0),
    withdrawn_note text CHECK (octet_length(withdrawn_note) <= 65536),
    created_at timestamptz NOT NULL,
    closed_at timestamptz,
    CHECK ((state = 'open') = (closed_at IS NULL)),
    CHECK ((answer IS NULL) = (answer_revision = 0))
);

CREATE INDEX questions_task ON questions (task_id, number);
CREATE INDEX questions_open ON questions (number) WHERE state = 'open';
