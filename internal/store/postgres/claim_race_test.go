package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestNoTaskIsHandedOutTwice is E4.2's race (TS-4, C-01 criterion 2): each round 50 claims, on
// their own connections at the same moment, pull from a lane of 20 ready tasks. Every round each
// task is claimed exactly once and 30 claims answer that nothing is ready.
func TestNoTaskIsHandedOutTwice(t *testing.T) {
	t.Parallel()
	const rounds, ready, claims = 100, 20, 50
	pool := scratchSchema(t)
	pool.SetMaxIdleConns(claims) // else all but two of the connections are made anew every round
	core := newCore(t, pool, func(p *ops.Ports) { p.Tasks = firstOnly{p.Tasks} })
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.SaveLane(ctx, c, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "race", Name: "race"}}); err != nil {
		t.Fatal(err)
	}
	lane := "race"
	for round := range rounds {
		filed := map[string]bool{}
		for _, key := range fileReady(t, core, ready, lane) {
			filed[key] = false
		}
		answers := make([]ops.ClaimAnswer, claims)
		errs := make([]error, claims)
		var wg sync.WaitGroup
		for i := range claims {
			wg.Go(func() { answers[i], errs[i] = core.ClaimTask(ctx, c, ops.QueueClaim{Lane: &lane}) })
		}
		wg.Wait()
		claimedOnce(t, round, filed, answers, errs)
	}
}

// firstOnly lists one task at most. In a claim only the answer "nothing is ready" lists tasks, to
// say why each of them waits: for all 20 that took most of this test's time, and it is not in the
// race, as the pull is over by then.
type firstOnly struct{ ops.TaskStore }

func (s firstOnly) ListTasks(ctx context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	q.Limit = min(q.Limit, 1)
	return s.TaskStore.ListTasks(ctx, q)
}

// filers is how many connections fileReady files on: one after another, most of the time goes in
// waiting for the server's answers.
const filers = 8

// fileReady files n ready tasks, in the lanes named by turns, and returns their keys.
func fileReady(t *testing.T, core *ops.Core, n int, lanes ...string) []string {
	t.Helper()
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	keys, errs := make([]string, n), make([]error, filers)
	var wg sync.WaitGroup
	for f := range filers {
		wg.Go(func() {
			for i := f; i < n && errs[f] == nil; i += filers {
				task, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": fmt.Sprintf("task %d", i), "goal": "g", "lane": lanes[i%len(lanes)]}})
				if err == nil {
					keys[i] = task.Key
					_, err = core.ReadyTask(ctx, c, ops.TaskReady{Task: task.Key})
				}
				errs[f] = err
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	return keys
}

// claimedOnce holds one round: no claim failed, each filed task went to exactly one claim and the
// rest found nothing ready.
func claimedOnce(t *testing.T, round int, filed map[string]bool, answers []ops.ClaimAnswer, errs []error) {
	t.Helper()
	none := 0
	for i, a := range answers {
		switch {
		case errs[i] != nil:
			t.Fatalf("round %d: claim %d: %v", round, i, errs[i])
		case !a.Claimed:
			none++
		default:
			taken, ok := filed[a.Task.Key]
			if !ok || taken {
				t.Fatalf("round %d: %s was handed out twice, or not filed this round", round, a.Task.Key)
			}
			filed[a.Task.Key] = true
		}
	}
	if want := len(answers) - len(filed); none != want {
		t.Fatalf("round %d: %d claims found nothing ready; want %d", round, none, want)
	}
	for key, taken := range filed {
		if !taken {
			t.Fatalf("round %d: %s was never claimed", round, key)
		}
	}
}
