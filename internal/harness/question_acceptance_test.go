package harness_test

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/transport"
)

// The questions' acceptance criteria (C-10, C-11, P-19 and rule Q-7; W4-06) on REST and on MCP,
// with onBoth's fresh core per surface: agent-0 claims and asks,
// the owner (or a relay on the owner's behalf) answers, and the test clock moves for leases.

// asking is one surface with the owner's token beside the consumer's.
type asking struct {
	*consumerOn
	owner string
}

func onBothAsking(t *testing.T, test func(t *testing.T, c asking)) {
	t.Helper()
	onBoth(t, func(t *testing.T, c *consumerOn) {
		test(t, asking{consumerOn: c, owner: harness.Token(t, c.s.h, domain.OwnerHandle, nil, domain.AllCapabilities())})
	})
}

func (c asking) write(token, op, path string, tool, args map[string]any) (outcome, map[string]any) {
	c.t.Helper()
	all := maps.Clone(tool)
	maps.Copy(all, args)
	return c.s.ask(c.t, token, call{op: op, method: http.MethodPost, path: path, body: jsonBody(args), args: all, key: c.key()})
}

// ask is question.ask on task as token; the answer's question key, or the refusal.
func (c asking) ask(token, task string, args map[string]any) (outcome, string) {
	c.t.Helper()
	o, got := c.write(token, ops.OpQuestionAsk, "/tasks/"+task+"/questions", map[string]any{"task": task}, args)
	return o, questionKey(got)
}

func (c asking) asked(token, task string, args map[string]any) string {
	c.t.Helper()
	o, key := c.ask(token, task, args)
	if !o.Accepted || key == "" {
		c.t.Fatalf("question.ask on %s %v: %+v", task, args, o)
	}
	return key
}

func (c asking) answer(token, q string, args map[string]any) outcome {
	c.t.Helper()
	o, _ := c.write(token, ops.OpQuestionAnswer, "/questions/"+q+"/answer", map[string]any{"question": q}, args)
	return o
}

func (c asking) withdraw(token, q string, args map[string]any) outcome {
	c.t.Helper()
	o, _ := c.write(token, ops.OpQuestionWithdraw, "/questions/"+q+"/withdraw", map[string]any{"question": q}, args)
	return o
}

// questions is question.list of task in the states named, as the owner.
func (c asking) questions(task string, states ...string) []any {
	c.t.Helper()
	q := url.Values{"task": {task}}
	args := map[string]any{"task": []any{task}}
	if len(states) > 0 {
		q.Set("state", strings.Join(states, ","))
		list := []any{}
		for _, s := range states {
			list = append(list, s)
		}
		args["state"] = list
	}
	o, got := c.s.ask(c.t, c.owner, call{op: ops.OpQuestionList, method: http.MethodGet, path: "/questions?" + q.Encode(), args: args})
	if !o.Accepted {
		c.t.Fatalf("question.list of %s: %+v", task, o)
	}
	items, _ := got["items"].([]any)
	return items
}

// questionKey is a question write's key: REST answers the question, MCP the question and its task.
func questionKey(got map[string]any) string {
	if k, ok := got["key"].(string); ok {
		return k
	}
	k, _ := at(got, "question", "key").(string)
	return k
}

// claimedTask readies a task in opus and claims it as the consumer: its key and the attempt's id.
func (c asking) claimedTask(title string) (string, string) {
	c.t.Helper()
	task := c.ready(title, "opus", nil)
	got := c.claimed(map[string]any{"task": task.Key})
	id, _ := at(got, "attempt", "id").(string)
	return task.Key, id
}

func (c asking) storedAttempt(id string) domain.Attempt {
	c.t.Helper()
	a, err := c.s.h.Store.Attempt(context.Background(), uuid.MustParse(id))
	if err != nil {
		c.t.Fatal(err)
	}
	return a
}

var choices = map[string]any{
	"body":           "Postgres or SQLite for the pool data?",
	"options":        []any{map[string]any{"key": "a", "label": "Postgres"}, map[string]any{"key": "b", "label": "SQLite", "detail": "one file"}},
	"recommendation": "a, because the cluster already runs it",
}

// C-10 criterion 1: a question raised under a claim, with options and a recommendation, puts the task
// in needs_owner, stores the question as asked, makes the attempt wait, and lists the question among
// what waits for the owner.
func TestC10_AC1_AQuestionMakesTheTaskWaitForTheOwner(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, attempt := c.claimedTask("asks")
		q := c.asked(c.token, key, choices)
		if task := c.task(key); task.Status != domain.StatusNeedsOwner || deref(task.StatusReason) != domain.ReasonQuestion {
			t.Errorf("the task after the question: %s %v", task.Status, task.StatusReason)
		}
		if a := c.storedAttempt(attempt); a.State != domain.AttemptWaiting || a.LeaseExpiresAt != nil {
			t.Errorf("the attempt after the question: %s, lease %v", a.State, a.LeaseExpiresAt)
		}
		open := c.questions(key)
		if len(open) != 1 || at(open, 0, "key") != q || at(open, 0, "options", 1, "label") != "SQLite" ||
			at(open, 0, "recommendation") != choices["recommendation"] || at(open, 0, "attempt_id") != attempt || at(open, 0, "blocking") != true {
			t.Errorf("what waits for the owner: %v", open)
		}
	})
}

// C-10 criterion 2: while the task waits in needs_owner its lease does not run out and it is not
// stuck: hours later the sweep ends nothing and the lease reads stopped.
func TestC10_AC2_AWaitingTaskNeitherExpiresNorLooksStuck(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, attempt := c.claimedTask("waits")
		c.asked(c.token, key, map[string]any{"body": "Which?"})
		c.s.h.Clock.Advance(6 * time.Hour)
		if n := c.sweep(); n != 0 {
			t.Errorf("the sweep ended %d attempts", n)
		}
		peek := c.peek(map[string]any{"lane": "opus"})
		if at(peek, "lanes", 0, "open_attempts", 0, "id") != attempt || at(peek, "lanes", 0, "open_attempts", 0, "lease_state") != string(domain.LeaseStopped) {
			t.Errorf("the open attempt while waiting: %v", peek)
		}
		if c.task(key).Status != domain.StatusNeedsOwner {
			t.Errorf("the task left needs_owner: %s", c.task(key).Status)
		}
	})
}

// C-10 criterion 3: a question with no text is refused.
func TestC10_AC3_AQuestionWithNoTextIsRefused(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, _ := c.claimedTask("empty")
		for _, args := range []map[string]any{{}, {"body": ""}, {"body": " \n"}} {
			if o, _ := c.ask(c.token, key, args); o.Accepted || o.Code != string(domain.CodeValidationFailed) {
				t.Errorf("a question %v: %+v", args, o)
			}
		}
		if c.task(key).Status != domain.StatusClaimed {
			t.Errorf("a refused question moved the task to %s", c.task(key).Status)
		}
	})
}

// C-10 criterion 4: two questions on one task are both listed and each is answered by itself; the
// task waits until both are.
func TestC10_AC4_TwoQuestionsAreListedAndAnsweredSeparately(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, _ := c.claimedTask("two")
		first, second := c.asked(c.token, key, map[string]any{"body": "First?"}), c.asked(c.token, key, map[string]any{"body": "Second?"})
		if open := c.questions(key); len(open) != 2 || at(open, 0, "key") != first || at(open, 1, "key") != second {
			t.Fatalf("both listed: %v", open)
		}
		if o := c.answer(c.owner, first, map[string]any{"answer": "yes"}); !o.Accepted || c.task(key).Status != domain.StatusNeedsOwner {
			t.Errorf("the first answered: %+v, task %s", o, c.task(key).Status)
		}
		if o := c.answer(c.owner, second, map[string]any{"answer": "no"}); !o.Accepted || c.task(key).Status != domain.StatusInProgress {
			t.Errorf("the second answered: %+v, task %s", o, c.task(key).Status)
		}
		answered := c.questions(key, "answered")
		if len(answered) != 2 || at(answered, 0, "answer") != "yes" || at(answered, 1, "answer") != "no" {
			t.Errorf("each answered by itself: %v", answered)
		}
	})
}

// C-10 criterion 5: a worker's STATUS approval is a question with the options approve and decline.
func TestC10_AC5_AnApprovalIsAQuestionWithApproveAndDecline(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, _ := c.claimedTask("approval")
		q := c.asked(c.token, key, map[string]any{
			"body": "May I push to main?", "recommendation": "approve",
			"options": []any{map[string]any{"key": domain.OptionApprove, "label": "Approve"}, map[string]any{"key": domain.OptionDecline, "label": "Decline"}},
		})
		open := c.questions(key)
		if at(open, 0, "options", 0, "key") != domain.OptionApprove || at(open, 0, "options", 1, "key") != domain.OptionDecline {
			t.Errorf("the approval question: %v", open)
		}
		if o := c.answer(c.owner, q, map[string]any{"answer": "approve", "chosen_option": "maybe"}); o.Accepted || o.Code != string(domain.CodeValidationFailed) {
			t.Errorf("an option it does not offer: %+v", o)
		}
		version := c.task(key).Version
		c.refusesUnreviewed(t, key, q, version, version-1)
		if o := c.answer(c.owner, q, map[string]any{"answer": "Yes, push.", "expected_version": version, "chosen_option": domain.OptionApprove}); !o.Accepted {
			t.Errorf("approve: %+v", o)
		}
		if got := c.questions(key, "answered"); at(got, 0, "chosen_option") != domain.OptionApprove {
			t.Errorf("the decision: %v", got)
		}
	})
}

// refusesUnreviewed holds that a decision on a version the owner did not review changes nothing.
func (c asking) refusesUnreviewed(t *testing.T, key, q string, version, stale any) {
	t.Helper()
	for _, args := range []map[string]any{
		{"answer": "yes", "chosen_option": domain.OptionApprove},
		{"answer": "no", "chosen_option": domain.OptionDecline, "expected_version": stale},
	} {
		if o := c.answer(c.owner, q, args); o.Accepted || c.task(key).Version != version {
			t.Fatalf("unreviewed decision: %+v", o)
		}
	}
}

// verbatim is an answer whose spaces, lines and Markdown must come back byte for byte.
const verbatim = "  Go with **B**.\n\n- because the pool is small  \n"

// C-11 criterion 1: once answered, the next heartbeat says an answer arrived and the next read shows
// it; the answer is stored on the question word for word.
func TestC11_AC1_AHeartbeatSaysAnAnswerArrived(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, attempt := c.claimedTask("told")
		q := c.asked(c.token, key, map[string]any{"body": "Which?"})
		if o := c.answer(c.owner, q, map[string]any{"answer": verbatim}); !o.Accepted {
			t.Fatalf("answer: %+v", o)
		}
		o, got := c.attempt(c.token, ops.OpAttemptHeartbeat, attempt, nil)
		if !o.Accepted || !holds(at(got, "notices"), ops.OpQuestionAnswer) {
			t.Errorf("the heartbeat after the answer: %+v %v", o, got)
		}
		if _, again := c.attempt(c.token, ops.OpAttemptHeartbeat, attempt, nil); holds(at(again, "notices"), ops.OpQuestionAnswer) {
			t.Errorf("a notice is told once: %v", again)
		}
		if task := c.task(key); deref(task.StatusReason) != domain.ReasonAnswered {
			t.Errorf("the task read after the answer: %v", task.StatusReason)
		}
		if got := c.questions(key, "answered"); at(got, 0, "answer") != verbatim {
			t.Errorf("the answer as stored: %q", at(got, 0, "answer"))
		}
	})
}

// C-11 criterion 2: with the answer the task is in progress again under the same claim, with a lease
// that starts at the answer.
func TestC11_AC2_TheAnswerResumesTheSameClaimWithAFreshLease(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, attempt := c.claimedTask("resumes")
		q := c.asked(c.token, key, map[string]any{"body": "Which?"})
		c.s.h.Clock.Advance(3 * time.Hour)
		c.answer(c.owner, q, map[string]any{"answer": "B"})
		task, a, now := c.task(key), c.storedAttempt(attempt), c.s.h.Clock.Now()
		if task.Status != domain.StatusInProgress || task.CurrentAttemptID == nil || task.CurrentAttemptID.String() != attempt {
			t.Errorf("the task after the answer: %s under %v", task.Status, task.CurrentAttemptID)
		}
		if a.State != domain.AttemptRunning || a.LeaseExpiresAt == nil || !a.LeaseExpiresAt.After(now) || !a.LastHeartbeatAt.Equal(now) {
			t.Errorf("the attempt after the answer: %s, lease %v at %v", a.State, a.LeaseExpiresAt, now)
		}
	})
}

// C-11 criterion 3: a claim released while it waits leaves the task in needs_owner; the answer makes
// it ready, and the next consumer's bundle holds the question and the answer.
func TestC11_AC3_AReleasedWaitEndsInReadyWithTheAnswerInTheNextBundle(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, attempt := c.claimedTask("released")
		q := c.asked(c.token, key, map[string]any{"body": "Which lane next?"})
		if o, _ := c.attempt(c.token, ops.OpAttemptRelease, attempt, map[string]any{"reason": "the lane needs the tab"}); !o.Accepted {
			t.Fatalf("release while waiting: %+v", o)
		}
		if task := c.task(key); task.Status != domain.StatusNeedsOwner || task.CurrentAttemptID != nil || deref(task.ResumeStatus) != domain.StatusReady {
			t.Fatalf("the task after the release: %s, attempt %v, resume %v", task.Status, task.CurrentAttemptID, task.ResumeStatus)
		}
		c.answer(c.owner, q, map[string]any{"answer": "opus"})
		if task := c.task(key); task.Status != domain.StatusReady {
			t.Fatalf("the task after the answer: %s", task.Status)
		}
		got := c.claimed(map[string]any{"task": key})
		if at(got, "bundle", "questions", 0, "key") != q || at(got, "bundle", "questions", 0, "answer") != "opus" ||
			at(got, "bundle", "questions", 0, "body") != "Which lane next?" {
			t.Errorf("the next bundle: %v", at(got, "bundle", "questions"))
		}
	})
}

// C-11 criterion 4 and P-19 criterion 3: a second answer is refused unless it is a revision; a
// revision replaces the answer, the first stays in the history, and the holder is told.
func TestC11_AC4_P19_AC3_ASecondAnswerIsARevision(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, attempt := c.claimedTask("revised")
		q := c.asked(c.token, key, map[string]any{"body": "Which?", "blocking": false})
		c.answer(c.owner, q, map[string]any{"answer": "A"})
		c.attempt(c.token, ops.OpAttemptHeartbeat, attempt, nil) // told of the first answer
		if o := c.answer(c.owner, q, map[string]any{"answer": "B"}); o.Accepted || o.Code != string(domain.CodeQuestionClosed) {
			t.Errorf("a second answer: %+v", o)
		}
		if o := c.answer(c.owner, q, map[string]any{"answer": "B", "revision": true}); !o.Accepted {
			t.Errorf("a revision: %+v", o)
		}
		got := c.questions(key, "answered")
		if at(got, 0, "answer") != "B" || at(got, 0, "answer_revision") != float64(2) {
			t.Errorf("after the revision: %v", got)
		}
		if !holds(c.history(key, ops.OpQuestionAnswer), `"before":"A"`, `"after":"B"`) {
			t.Errorf("the first answer is not in the history")
		}
		if _, beat := c.attempt(c.token, ops.OpAttemptHeartbeat, attempt, nil); !holds(at(beat, "notices"), ops.OpQuestionAnswer) {
			t.Errorf("the holder is not told of the revision: %v", beat)
		}
	})
}

// history is the events about task of the action, as stored.
func (c asking) history(key, action string) []domain.Event {
	c.t.Helper()
	task := c.task(key)
	events, err := c.s.h.Store.Events(context.Background(), ops.EventQuery{Through: 1 << 40, Limit: domain.PageMax, TaskID: &task.ID, Action: &action})
	if err != nil {
		c.t.Fatal(err)
	}
	return events
}

// P-19 criterion 1: a Producer with relay records the owner's answer verbatim, on the owner's
// behalf, with who relayed it and when.
func TestP19_AC1_ARelayedAnswerIsKeptVerbatimOnTheOwnersBehalf(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		caps := []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapRelay}
		relay := harness.Token(t, c.s.h, "conductor", caps, caps)
		key, _ := c.claimedTask("relayed")
		q := c.asked(c.token, key, map[string]any{"body": "Which?"})
		if o := c.answer(relay, q, map[string]any{"answer": verbatim}); o.Accepted || o.Code != string(domain.CodeForbidden) {
			t.Errorf("relay without on_behalf_of: %+v", o)
		}
		if o := c.answer(relay, q, map[string]any{"answer": verbatim, "on_behalf_of": domain.OwnerHandle}); !o.Accepted {
			t.Fatalf("relayed: %+v", o)
		}
		got := c.questions(key, "answered")
		if at(got, 0, "answer") != verbatim || at(got, 0, "answered_by") != "conductor" || at(got, 0, "answered_on_behalf_of") != domain.OwnerHandle ||
			at(got, 0, "answered_at") != c.s.h.Clock.Now().UTC().Format(transport.TimeFormat) {
			t.Errorf("the relayed answer: %v", got)
		}
	})
}

// P-19 criterion 2: the answer takes the task back to the status it held before the question, and the
// history shows the round trip.
func TestP19_AC2_TheTaskReturnsWhereItWasAndTheHistoryShowsIt(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		task := c.ready("round trip", "opus", nil)
		q := c.asked(c.owner, task.Key, map[string]any{"body": "Still wanted?"})
		if c.task(task.Key).Status != domain.StatusNeedsOwner {
			t.Fatalf("a Producer's question on a ready task: %s", c.task(task.Key).Status)
		}
		c.answer(c.owner, q, map[string]any{"answer": "yes"})
		if got := c.task(task.Key); got.Status != domain.StatusReady {
			t.Errorf("after the answer: %s", got.Status)
		}
		asked, answered := c.history(task.Key, ops.OpQuestionAsk), c.history(task.Key, ops.OpQuestionAnswer)
		if len(asked) != 2 || deref(asked[0].ToStatus) != domain.StatusNeedsOwner || len(answered) != 2 ||
			deref(answered[0].FromStatus) != domain.StatusNeedsOwner || deref(answered[0].ToStatus) != domain.StatusReady {
			t.Errorf("the round trip: %+v then %+v", asked, answered)
		}
	})
}

// Rule Q-7: the asker or a Producer withdraws a question with a note, and the task goes on; anyone
// else is refused.
func TestQ7_TheAskerWithdrawsAQuestionWithANote(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		key, _ := c.claimedTask("withdrawn")
		q := c.asked(c.token, key, map[string]any{"body": "Which?"})
		consumer := []domain.Capability{domain.CapRead, domain.CapConsume}
		if o := c.withdraw(harness.Token(t, c.s.h, "worker-2", consumer, consumer), q, map[string]any{"note": "not mine"}); o.Code != string(domain.CodeForbidden) {
			t.Errorf("withdrawn by another worker: %+v", o)
		}
		if o := c.withdraw(c.token, q, nil); o.Code != string(domain.CodeValidationFailed) {
			t.Errorf("withdrawn with no note: %+v", o)
		}
		if o := c.withdraw(c.token, q, map[string]any{"note": "the owner answered in the tab"}); !o.Accepted || c.task(key).Status != domain.StatusInProgress {
			t.Errorf("withdrawn by the asker: %+v, task %s", o, c.task(key).Status)
		}
		if got := c.questions(key, "withdrawn"); at(got, 0, "withdrawn_note") != "the owner answered in the tab" {
			t.Errorf("the withdrawn question: %v", got)
		}
	})
}

// Rule Q-7 on a drop: dropping a task withdraws its open blocking questions; one that does not
// block stays open and may be answered after (Q-8), without reopening the task.
func TestQ7_ADropWithdrawsTheBlockingQuestions(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		dropped := c.file("dropped", "opus", nil)
		blocking := c.asked(c.owner, dropped.Key, map[string]any{"body": "Blocking?"})
		later := c.asked(c.owner, dropped.Key, map[string]any{"body": "Later?", "blocking": false})
		if _, err := c.s.h.DropTask(c.ctx, acceptOwner, ops.TaskDrop{Task: dropped.Key, Drop: domain.DropInput{Resolution: "obsolete"}, Reason: new("not needed")}); err != nil {
			t.Fatal(err)
		}
		open, withdrawn := c.questions(dropped.Key), c.questions(dropped.Key, "withdrawn")
		if len(open) != 1 || at(open, 0, "key") != later || len(withdrawn) != 1 || at(withdrawn, 0, "key") != blocking {
			t.Errorf("after the drop: open %v, withdrawn %v", open, withdrawn)
		}
		if o := c.answer(c.owner, later, map[string]any{"answer": "follow up"}); !o.Accepted || c.task(dropped.Key).Status != domain.StatusDropped {
			t.Errorf("answered after the drop: %+v, task %s", o, c.task(dropped.Key).Status)
		}
	})
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
