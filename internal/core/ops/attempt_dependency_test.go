package ops_test

import (
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

func TestLeaseWithDependency(t *testing.T) {
	for _, path := range []string{"heartbeat", "finish", "started", "start", "direct", "askStarted", "question"} {
		t.Run(path, func(t *testing.T) { checkLeaseWithDependency(t, path) })
	}
}

// checkLeaseWithDependency claims work, adds a dependency under the claim, then goes on by path.
func checkLeaseWithDependency(t *testing.T, path string) {
	r := newQueueRig(t)
	x := r.ready("work", "opus", domain.PriorityNormal)
	y := r.ready("input", "sonnet", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Task: &x.Key})
	call := ops.AttemptCall{Attempt: a.Attempt.Attempt.ID.String()}
	advanceClaim(t, r, call, path)
	if _, err := r.h.AddLink(r.ctx, ownerOnUI, ops.LinkAdd{Link: domain.LinkInput{From: x.Key, To: y.Key, Kind: "depends_on"}}); err != nil {
		t.Fatal(err)
	}
	var err error
	switch path {
	case "askStarted":
		askAndResume(t, r, call)
		return
	case "start", "direct":
		handInAfterDependency(t, r, call, path)
		return
	case "heartbeat":
		_, err = r.h.Heartbeat(r.ctx, r.one, call)
	case "question":
		_, err = r.h.AskQuestion(r.ctx, r.one, ops.QuestionAsk{Task: x.Key, Attempt: &call.Attempt, Question: domain.QuestionInput{Body: new("Which?"), Blocking: new(true)}})
	default:
		var got ops.AttemptAnswer
		got, err = r.h.FinishAttempt(r.ctx, r.one, doneFinish(call))
		if path == "started" {
			if err != nil || !got.Revived || got.Task.Status != domain.StatusDone {
				t.Fatalf("late handoff: %v", err)
			}
			return
		}
	}
	if ref, ok := domain.RefusalOf(err); !ok || !slices.Contains(ref.NotEligibleBecause, domain.NotEligibleDependencyOpen) {
		t.Fatalf("expected dependency_open, got %v", err)
	}
}

// advanceClaim starts the claim, lets its lease expire, or both, as the path needs.
func advanceClaim(t *testing.T, r *queueRig, call ops.AttemptCall, path string) {
	t.Helper()
	if path == "started" || path == "askStarted" {
		if _, err := r.h.StartAttempt(r.ctx, r.one, call); err != nil {
			t.Fatal(err)
		}
	}
	if path == "heartbeat" || path == "finish" || path == "started" {
		r.h.Clock.Advance(24 * time.Hour)
		if r.sweep() != 1 {
			t.Fatal("expected expiry")
		}
	}
}

func askAndResume(t *testing.T, r *queueRig, call ops.AttemptCall) {
	t.Helper()
	q, err := ask(r.h, r.one, &call.Attempt, true)
	if err != nil || q.Task.Status != domain.StatusNeedsOwner {
		t.Fatalf("ask: %v", err)
	}
	res, err := r.h.AnswerQuestion(r.ctx, ownerOnUI, ops.QuestionAnswer{Question: q.Question.Question.ID.String(), Answer: new("Yes")})
	if err != nil || res.Task.Status != domain.StatusInProgress {
		t.Fatalf("resume: %v", err)
	}
}

func handInAfterDependency(t *testing.T, r *queueRig, call ops.AttemptCall, path string) {
	t.Helper()
	if path == "start" {
		if _, err := r.h.StartAttempt(r.ctx, r.one, call); err != nil {
			t.Error(err)
		}
		if _, err := r.h.Heartbeat(r.ctx, r.one, call); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.h.FinishAttempt(r.ctx, r.one, doneFinish(call))
	if err != nil || got.Task.Status != domain.StatusDone {
		t.Fatalf("hand in: %v", err)
	}
}
