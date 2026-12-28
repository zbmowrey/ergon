package ops_test

import (
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

func TestLeaseWithDependency(t *testing.T) {
	for _, path := range []string{"heartbeat", "finish", "started", "start", "question"} {
		t.Run(path, func(t *testing.T) {
			r := newQueueRig(t)
			x := r.ready("work", "opus", domain.PriorityNormal)
			y := r.ready("input", "sonnet", domain.PriorityNormal)
			a := r.claim(r.one, ops.QueueClaim{Task: &x.Key})
			call := ops.AttemptCall{Attempt: a.Attempt.Attempt.ID.String()}
			if path == "started" {
				if _, err := r.h.StartAttempt(r.ctx, r.one, call); err != nil {
					t.Fatal(err)
				}
			}
			if path != "start" && path != "question" {
				r.h.Clock.Advance(24 * time.Hour)
				if r.sweep() != 1 {
					t.Fatal("expected expiry")
				}
			}
			_, err := r.h.AddLink(r.ctx, ownerOnUI, ops.LinkAdd{Link: domain.LinkInput{From: x.Key, To: y.Key, Kind: "depends_on"}})
			if err != nil {
				t.Fatal(err)
			}
			switch path {
			case "heartbeat":
				_, err = r.h.Heartbeat(r.ctx, r.one, call)
			case "start":
				_, err = r.h.StartAttempt(r.ctx, r.one, call)
			case "question":
				_, err = r.h.AskQuestion(r.ctx, r.one, ops.QuestionAsk{Task: x.Key, Attempt: &call.Attempt, Question: domain.QuestionInput{Body: new("Which?"), Blocking: new(true)}})
			default:
				var got ops.AttemptAnswer
				got, err = r.h.FinishAttempt(r.ctx, r.one, ops.AttemptFinish{Attempt: call.Attempt, Outcome: new("done"), Summary: new("complete")})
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
		})
	}
}
