package domain_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

type transitionCase struct {
	name   string
	task   domain.Task
	move   domain.Move
	row    string // the row taken; empty for a refusal
	to     domain.Status
	reason domain.StatusReason
	resume domain.Status
	code   domain.Code // the refusal
}

func transitionCases() []transitionCase {
	held := func(t *domain.Task) { t.CurrentAttemptID = new(uuid.MustParse("01900000-0000-7000-8000-0000000000aa")) }
	approval := func(t *domain.Task) { t.RequiresApproval = true }
	wait := func(t *domain.Task) { t.ResumeStatus = new(domain.StatusReady) }
	note := new("why")
	return append([]transitionCase{
		{name: "create files into inbox", task: domain.Task{}, move: domain.Move{Op: "task.create"}, row: "T-01", to: "inbox"},
		{name: "ready when the rule holds", task: readyTask("inbox"), move: domain.Move{Op: "task.ready"}, row: "T-02", to: "ready"},
		{name: "ready with the rule failing", task: domain.Task{Title: "t", Status: "inbox"}, move: domain.Move{Op: "task.ready"}, code: "not_ready"},
		{
			name: "ready once approved", task: with(readyTask("inbox"), func(t *domain.Task) { approval(t); t.ApprovedAt = new(fixedNow()) }),
			move: domain.Move{Op: "task.ready"}, row: "T-02", to: "ready",
		},
		{name: "unready", task: readyTask("ready"), move: domain.Move{Op: "task.unready"}, row: "T-04", to: "inbox", reason: "unreadied"},
		{name: "unready a held task", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "task.unready"}, code: "task_held"},
		{
			name: "unready a held task by force", task: with(readyTask("claimed"), held), move: domain.Move{Op: "task.unready", Force: true},
			row: "T-04", to: "inbox", reason: "unreadied",
		},
		{
			name: "unready by the holder", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "task.unready", ByHolder: true},
			row: "T-04", to: "inbox", reason: "unreadied",
		},
		{
			name: "approved", task: with(with(readyTask("needs_owner"), approval), wait), move: domain.Move{Op: "task.decide_approval", Approved: true},
			row: "T-13", to: "ready", reason: "approved",
		},
		{
			name: "approved, rule fails since", task: with(domain.Task{Title: "t", Status: "needs_owner"}, wait),
			move: domain.Move{Op: "task.decide_approval", Approved: true}, row: "T-13", to: "inbox", reason: "approved",
		},
		{
			name: "approved, resuming an attempt", task: with(readyTask("needs_owner"), func(t *domain.Task) { t.ResumeStatus = new(domain.StatusInProgress) }),
			move: domain.Move{Op: "task.decide_approval", Approved: true}, code: "invalid_transition",
		},
		{name: "declined", task: readyTask("needs_owner"), move: domain.Move{Op: "task.decide_approval"}, row: "T-14", to: "inbox", reason: "approval_declined"},
		{
			name: "block from inbox", task: readyTask("inbox"), move: domain.Move{Op: "task.block", Note: note, BlockedOn: new("vendor")},
			row: "T-20", to: "blocked", reason: "manual", resume: "inbox",
		},
		{
			name: "block from ready, no response", task: readyTask("ready"), move: domain.Move{Op: "task.block", Note: note, Code: "no_response"},
			row: "T-20", to: "blocked", reason: "no_response", resume: "ready",
		},
		{name: "block without a reason", task: readyTask("ready"), move: domain.Move{Op: "task.block"}, code: "validation_failed"},
		{name: "block with another code", task: readyTask("ready"), move: domain.Move{Op: "task.block", Note: note, Code: "question"}, code: "validation_failed"},
		{name: "unblock to ready", task: with(readyTask("blocked"), wait), move: domain.Move{Op: "task.unblock"}, row: "T-21", to: "ready", reason: "unblocked"},
		{
			name: "unblock, lane archived", task: with(readyTask("blocked"), wait), move: domain.Move{Op: "task.unblock", Facts: domain.ReadyFacts{LaneArchived: true}},
			row: "T-21", to: "inbox", reason: "unblocked",
		},
		{
			name: "unblock, approval pending", task: with(with(readyTask("blocked"), wait), approval), move: domain.Move{Op: "task.unblock"},
			row: "T-21", to: "inbox", reason: "unblocked",
		},
		{
			name: "unblock back to inbox", task: with(readyTask("blocked"), func(t *domain.Task) { t.ResumeStatus = new(domain.StatusInbox) }),
			move: domain.Move{Op: "task.unblock"}, row: "T-21", to: "inbox", reason: "unblocked",
		},
		{name: "drop", task: readyTask("in_review"), move: domain.Move{Op: "task.drop", Note: note, Resolution: "obsolete"}, row: "T-22", to: "dropped"},
		{name: "drop as completed", task: readyTask("ready"), move: domain.Move{Op: "task.drop", Note: note, Resolution: "completed"}, code: "validation_failed"},
		{name: "drop without a reason", task: readyTask("ready"), move: domain.Move{Op: "task.drop", Resolution: "wont_do"}, code: "validation_failed"},
		{name: "close", task: readyTask("blocked"), move: domain.Move{Op: "task.close", Note: note}, row: "T-23", to: "done"},
		{name: "close in review", task: readyTask("in_review"), move: domain.Move{Op: "task.close", Note: note}, code: "invalid_transition"},
		{name: "reopen", task: readyTask("done"), move: domain.Move{Op: "task.reopen"}, row: "T-24", to: "inbox", reason: "reopened"},
		{name: "reopen to ready", task: readyTask("dropped"), move: domain.Move{Op: "task.reopen", Ready: true}, row: "T-24", to: "ready", reason: "reopened"},
		{
			name: "reopen to ready, rule fails", task: domain.Task{Title: "t", Status: "done"}, move: domain.Move{Op: "task.reopen", Ready: true},
			row: "T-24", to: "inbox", reason: "reopened",
		},
		{name: "ready a closed task", task: readyTask("done"), move: domain.Move{Op: "task.ready"}, code: "invalid_transition"},
		{name: "an operation that moves nothing", task: readyTask("inbox"), move: domain.Move{Op: "task.get"}, code: "invalid_transition"},
	}, slices.Concat(attemptTransitionCases(held, note), questionTransitionCases(held), approvalTransitionCases(held, approval))...)
}

// approvalTransitionCases drive the rows that end in the owner's approval (T-03, T-25, T-26).
func approvalTransitionCases(held, approval func(*domain.Task)) []transitionCase {
	return []transitionCase{
		{
			name: "expiry with approval pending", task: with(with(readyTask("claimed"), held), approval),
			move: domain.Move{Op: "lease.sweep"}, row: "T-26", to: "needs_owner", reason: "approval", resume: "ready",
		},
		{
			name: "ready awaiting approval", task: with(readyTask("inbox"), approval), move: domain.Move{Op: "task.ready"},
			row: "T-03", to: "needs_owner", reason: "approval", resume: "ready",
		},
		{
			name: "approved contract changed", task: readyTask("ready"), move: domain.Move{Op: "task.update"},
			row: "T-25", to: "needs_owner", reason: "approval", resume: "ready",
		},
	}
}

// questionTransitionCases drive the rows of a question (T-11 to T-13, Q-2, Q-3).
func questionTransitionCases(held func(*domain.Task)) []transitionCase {
	resume := func(s domain.Status) func(*domain.Task) { return func(t *domain.Task) { t.ResumeStatus = new(s) } }
	return []transitionCase{
		{
			name: "ask the holder's question", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "question.ask", ByHolder: true},
			row: "T-11", to: "needs_owner", reason: "question", resume: "in_progress",
		},
		{
			name: "ask on a claim", task: with(readyTask("claimed"), held), move: domain.Move{Op: "question.ask", ByHolder: true},
			row: "T-11", to: "needs_owner", reason: "question", resume: "in_progress",
		},
		{name: "ask on inbox", task: readyTask("inbox"), move: domain.Move{Op: "question.ask"}, row: "T-12", to: "needs_owner", reason: "question", resume: "inbox"},
		{name: "ask on ready", task: readyTask("ready"), move: domain.Move{Op: "question.ask"}, row: "T-12", to: "needs_owner", reason: "question", resume: "ready"},
		{name: "ask on a blocked task", task: readyTask("blocked"), move: domain.Move{Op: "question.ask"}, code: "invalid_transition"},
		{
			name: "answered, back to work", task: with(with(readyTask("needs_owner"), held), resume(domain.StatusInProgress)),
			move: domain.Move{Op: "question.answer"}, row: "T-13", to: "in_progress", reason: "answered",
		},
		{
			name: "answered, released while waiting", task: with(readyTask("needs_owner"), resume(domain.StatusReady)),
			move: domain.Move{Op: "question.answer"}, row: "T-13", to: "ready", reason: "answered",
		},
		{
			name: "withdrawn, back to inbox", task: with(readyTask("needs_owner"), resume(domain.StatusInbox)),
			move: domain.Move{Op: "question.withdraw"}, row: "T-13", to: "inbox", reason: "answered",
		},
		{
			name: "answered, the ready rule fails since", task: with(domain.Task{Title: "t", Status: "needs_owner"}, resume(domain.StatusReady)),
			move: domain.Move{Op: "question.answer"}, row: "T-13", to: "inbox", reason: "answered",
		},
	}
}

// attemptTransitionCases drive the rows of a claim and its attempt (T-05 to T-10, T-15 to T-19).
func attemptTransitionCases(held func(*domain.Task), note *string) []transitionCase {
	return []transitionCase{
		{name: "claim", task: readyTask("ready"), move: domain.Move{Op: "queue.claim"}, row: "T-05", to: "claimed"},
		{name: "start", task: with(readyTask("claimed"), held), move: domain.Move{Op: "attempt.start", ByHolder: true}, row: "T-06", to: "in_progress"},
		{
			name: "release", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "attempt.release", Note: note, ByHolder: true},
			row: "T-07", to: "ready", reason: "released",
		},
		{name: "release by another", task: with(readyTask("claimed"), held), move: domain.Move{Op: "attempt.release", Note: note}, code: "task_held"},
		{name: "release without a reason", task: with(readyTask("claimed"), held), move: domain.Move{Op: "attempt.release", ByHolder: true}, code: "validation_failed"},
		{name: "lease ran out", task: with(readyTask("claimed"), held), move: domain.Move{Op: "lease.sweep"}, row: "T-08", to: "ready", reason: "lease_expired"},
		{
			name: "lease ran out, attempts exhausted", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "lease.sweep", Exhausted: true},
			row: "T-09", to: "blocked", reason: "attempts_exhausted", resume: "ready",
		},
		{name: "revive a claim", task: readyTask("ready"), move: domain.Move{Op: "attempt.heartbeat"}, row: "T-10", to: "claimed", reason: "revived"},
		{
			name: "revive a started attempt", task: readyTask("blocked"), move: domain.Move{Op: "attempt.heartbeat", Started: true},
			row: "T-10", to: "in_progress", reason: "revived",
		},
		{name: "finish done", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "attempt.finish", Outcome: "done", ByHolder: true}, row: "T-15", to: "done"},
		{
			name: "finish done, review required", task: with(readyTask("in_progress"), func(t *domain.Task) { held(t); t.ReviewRequired = true }),
			move: domain.Move{Op: "attempt.finish", Outcome: "done", ByHolder: true}, row: "T-16", to: "in_review",
		},
		{
			name: "finish partial", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "attempt.finish", Outcome: "partial", Note: note, ByHolder: true},
			row: "T-17", to: "blocked", reason: "attempt_partial", resume: "ready",
		},
		{
			name: "finish blocked", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "attempt.finish", Outcome: "blocked", ByHolder: true},
			row: "T-17", to: "blocked", reason: "attempt_blocked", resume: "ready",
		},
		{
			name: "finish failed", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "attempt.finish", Outcome: "failed", ByHolder: true},
			row: "T-17", to: "blocked", reason: "attempt_failed", resume: "ready",
		},
		{name: "finish released", task: with(readyTask("in_progress"), held), move: domain.Move{Op: "attempt.finish", Outcome: "released", ByHolder: true}, code: "validation_failed"},
		{name: "accept a review", task: readyTask("in_review"), move: domain.Move{Op: "review.accept", Note: note}, row: "T-18", to: "done"},
		{name: "accept a task not in review", task: readyTask("in_progress"), move: domain.Move{Op: "review.accept"}, code: "invalid_transition"},
		{
			name: "request changes", task: readyTask("in_review"), move: domain.Move{Op: "review.request_changes", Note: note},
			row: "T-19", to: "ready", reason: "changes_requested",
		},
		{name: "request changes with no note", task: readyTask("in_review"), move: domain.Move{Op: "review.request_changes"}, code: "validation_failed"},
		{name: "finish a claim", task: with(readyTask("claimed"), held), move: domain.Move{Op: "attempt.finish", Outcome: "done", ByHolder: true}, code: "invalid_transition"},
	}
}

// The rows of docs/02-domain-model.md section 13.3 built so far, typed from the doc:
// id, operation, from, to, who, reasons, and F-1's star.
func docTransitions() []string {
	return []string{
		"T-01 task.create [] [inbox] [produce] [] false",
		"T-02 task.ready [inbox] [ready] [produce] [] false",
		"T-03 task.ready [inbox] [needs_owner] [produce] [approval] false",
		"T-04 task.unready [ready claimed in_progress] [inbox] [produce] [unreadied] true",
		"T-05 queue.claim [ready] [claimed] [consume dispatch] [] false",
		"T-06 attempt.start [claimed] [in_progress] [] [] false",
		"T-07 attempt.release [claimed in_progress] [ready] [produce] [released] true",
		"T-08 lease.sweep [claimed in_progress] [ready] [] [lease_expired] false",
		"T-09 lease.sweep [claimed in_progress] [blocked] [] [attempts_exhausted] false",
		"T-10 attempt.heartbeat [ready blocked] [claimed in_progress] [] [revived] false",
		"T-11 question.ask [claimed in_progress] [needs_owner] [] [question] false",
		"T-12 question.ask [inbox ready] [needs_owner] [produce] [question] false",
		"T-13 task.decide_approval [needs_owner] [ready inbox] [admin relay] [approved] false",
		"T-13 question.answer [needs_owner] [in_progress ready inbox] [admin relay] [answered] false",
		"T-13 task.update [needs_owner] [inbox] [produce] [unreadied] false",
		"T-13 question.withdraw [needs_owner] [in_progress ready inbox] [produce] [answered] false",
		"T-14 task.decide_approval [needs_owner] [inbox] [admin relay] [approval_declined] false",
		"T-15 attempt.finish [in_progress] [done] [] [] false",
		"T-16 attempt.finish [in_progress] [in_review] [] [] false",
		"T-17 attempt.finish [in_progress] [blocked] [] [attempt_partial attempt_blocked attempt_failed] false",
		"T-18 review.accept [in_review] [done] [admin relay produce] [] false",
		"T-19 review.request_changes [in_review] [ready] [admin relay produce] [changes_requested] false",
		"T-20 task.block [inbox ready claimed in_progress] [blocked] [produce] [manual no_response] true",
		"T-21 task.unblock [blocked] [ready inbox] [produce] [unblocked] false",
		"T-22 task.drop [inbox ready claimed in_progress needs_owner blocked in_review] [dropped] [produce] [] true",
		"T-23 task.close [inbox ready claimed in_progress needs_owner blocked] [done] [produce] [] true",
		"T-24 task.reopen [done dropped] [inbox ready] [produce] [reopened] false",
		"T-25 task.update [ready] [needs_owner] [produce] [approval] false",
		"T-26 attempt.release [claimed in_progress] [needs_owner] [produce] [approval] true",
		"T-26 lease.sweep [claimed in_progress] [needs_owner] [] [approval] false",
		"T-26 review.request_changes [in_review] [needs_owner] [admin relay produce] [approval] false",
	}
}

func TestTransitionTableIsThatOfTheDomainModel(t *testing.T) {
	var got []string
	for _, r := range domain.Transitions() {
		got = append(got, fmt.Sprintf("%s %s %v %v %v %v %v", r.ID, r.Op, r.From, r.To, r.Who, r.Reasons, r.Force))
	}
	if want := docTransitions(); !slices.Equal(got, want) {
		t.Errorf("the table differs from 13.3:\n got %q\nwant %q", got, want)
	}
}

// TS-1: every row of the table is driven, and each case lands where the table says.
func TestEveryTransitionOfTheTable(t *testing.T) {
	driven := map[string]bool{}
	for _, c := range transitionCases() {
		step, err := domain.Transit(&c.task, c.move)
		if c.code != "" {
			if r, ok := domain.RefusalOf(err); !ok || r.Code != c.code {
				t.Errorf("%s: want %s, got %v", c.name, c.code, err)
			}
			continue
		}
		if err != nil || step.Transition != c.row || step.From != c.task.Status || step.To != c.to ||
			deref(step.Reason) != c.reason || deref(step.ResumeStatus) != c.resume || step.Note != c.move.Note {
			t.Errorf("%s: Transit = %+v, %v; want %s to %s (reason %q, resume %q)", c.name, step, err, c.row, c.to, c.reason, c.resume)
		}
		driven[c.row] = true
	}
	for _, r := range domain.Transitions() {
		if !driven[r.ID] {
			t.Errorf("row %s is driven by no case", r.ID)
		}
	}
}

func TestATransitionOutsideTheTableListsWhatIsAllowed(t *testing.T) {
	task := readyTask("done")
	r, ok := domain.RefusalOf(func() error { _, err := domain.Transit(&task, domain.Move{Op: "task.block"}); return err }())
	if !ok || r.Code != domain.CodeInvalidTransition || r.Status != "done" || joined(r.Allowed) != "task.reopen" {
		t.Fatalf("want invalid_transition from done allowing task.reopen, got %v", r)
	}
	if got := joined(domain.AllowedFrom("ready")); got != "attempt.heartbeat question.ask queue.claim task.block task.close task.drop task.unready task.update" {
		t.Errorf("AllowedFrom(ready) = %q", got)
	}
}

func TestEveryRowSetsAReasonItsTargetTakes(t *testing.T) {
	for _, r := range domain.Transitions() {
		for _, to := range r.To {
			allowed, nullOK := domain.ReasonsFor(to)
			if len(r.Reasons) == 0 && !nullOK {
				t.Errorf("%s: %s needs a reason and the row sets none", r.ID, to)
			}
			for _, reason := range r.Reasons {
				if !slices.Contains(allowed, reason) {
					t.Errorf("%s: %s does not take reason %s", r.ID, to, reason)
				}
			}
		}
	}
}

func TestApplyStepSetsTheStatusFields(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 999, time.UTC)
	task := with(readyTask("inbox"), func(t *domain.Task) { t.ResultAttemptID = new(uuid.New()) })
	steps := []domain.Move{
		{Op: "task.block", Note: new("waiting"), BlockedOn: new("vendor")},
		{Op: "task.unblock"},
		{Op: "task.drop", Note: new("gone"), Resolution: "obsolete"},
		{Op: "task.reopen", Ready: true},
	}
	var seen []string
	for i, m := range steps {
		step, err := domain.Transit(&task, m)
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		domain.ApplyStep(&task, step, now.Add(time.Duration(i)*time.Hour))
		seen = append(seen, string(task.Status)+"/"+string(deref(task.Resolution))+"/"+deref(task.BlockedOn)+"/"+
			string(deref(task.ResumeStatus)))
	}
	if got := joined(seen); got != "blocked//vendor/inbox inbox/// dropped/obsolete// ready///" {
		t.Errorf("status/resolution/blocked_on/resume after each step: %s", got)
	}
	if task.ClosedAt != nil || task.ResultAttemptID != nil || deref(task.StatusReason) != "reopened" || task.StatusNote != nil {
		t.Errorf("a reopen clears closed_at, result_attempt_id and the note: %+v", task)
	}
	if !task.StatusChangedAt.Equal(now.Add(3*time.Hour).Truncate(time.Microsecond)) || task.FirstReadyAt == nil || !task.FirstReadyAt.Equal(*task.ReadyAt) {
		t.Errorf("times: changed %v, first ready %v, ready %v", task.StatusChangedAt, task.FirstReadyAt, task.ReadyAt)
	}
}

func fixedNow() time.Time { return time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC) }

func deref[T ~string](p *T) T {
	if p == nil {
		return ""
	}
	return *p
}

// ERG-1330: every move writes its note to status_note, which holds LineMax characters, so a longer
// note is refused validation_failed naming the field the call sent it in; LineMax characters pass.
func TestTransitRefusesANoteLongerThanStatusNote(t *testing.T) {
	for _, c := range []struct {
		op, field string
		task      domain.Task
	}{
		{op: "task.close", field: "reason", task: domain.Task{Status: "inbox"}},
		{op: "task.block", field: "reason", task: domain.Task{Status: "ready"}},
		{op: "review.accept", field: "note", task: domain.Task{Status: "in_review"}},
	} {
		long := strings.Repeat("é", domain.LineMax+1)
		_, err := domain.Transit(&c.task, domain.Move{Op: c.op, Note: &long})
		if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeValidationFailed || len(r.Fields) != 1 || r.Fields[0].Field != c.field {
			t.Errorf("%s with a %d-character note: %v; want validation_failed on %s", c.op, domain.LineMax+1, err, c.field)
		}
		fits := long[:len(long)-len("é")]
		if _, err := domain.Transit(&c.task, domain.Move{Op: c.op, Note: &fits, BlockedOn: new("x")}); err != nil {
			t.Errorf("%s with a %d-character note: %v", c.op, domain.LineMax, err)
		}
	}
}
