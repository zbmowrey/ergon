package ops_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// TestAttemptReadsRefuseWhatIsNotValid: attempt.get and attempt.list refuse an id that is no id, an
// attempt, task or holder that does not exist, a filter or order outside its values and a cursor
// that is not on the list (W4-05).
func TestAttemptReadsRefuseWhatIsNotValid(t *testing.T) {
	r := newQueueRig(t)
	r.ready("one", "opus", domain.PriorityNormal)
	r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	get := func(ref string) error { return errOf(r.h.GetAttempt(r.ctx, r.one, ref)) }
	list := func(in ops.AttemptList) error { return errOf(r.h.ListAttempts(r.ctx, r.one, in)) }
	r.refused("an id that is no id", domain.CodeValidationFailed, get("nope"))
	r.refused("no such attempt", domain.CodeNotFound, get(uuid.NewString()))
	r.refused("a state outside the states", domain.CodeValidationFailed, list(ops.AttemptList{States: []string{"stuck"}}))
	r.refused("an outcome outside the outcomes", domain.CodeValidationFailed, list(ops.AttemptList{Outcomes: []string{"won"}}))
	r.refused("a lease state outside the lease states", domain.CodeValidationFailed, list(ops.AttemptList{LeaseStates: []string{"dead"}}))
	r.refused("an order outside the orders", domain.CodeValidationFailed, list(ops.AttemptList{Order: "number"}))
	r.refused("a page too long", domain.CodeValidationFailed, list(ops.AttemptList{Limit: 201}))
	r.refused("no such task", domain.CodeNotFound, list(ops.AttemptList{Tasks: []string{"ERG-99"}}))
	r.refused("no such holder", domain.CodeNotFound, list(ops.AttemptList{Holders: []string{"nobody"}}))
	r.refused("no such claimer", domain.CodeNotFound, list(ops.AttemptList{ClaimedBy: []string{"nobody"}}))
	r.refused("a cursor that is no id", domain.CodeValidationFailed, list(ops.AttemptList{Cursor: "x"}))
	r.refused("a cursor that is on no list", domain.CodeValidationFailed, list(ops.AttemptList{Cursor: uuid.NewString()}))
}

// TestAttemptListFiltersByClaimerLaneAndOrder: claimed_by and holder name actors by handle, and the
// order can be the claim's time.
func TestAttemptListFiltersByClaimerLaneAndOrder(t *testing.T) {
	r := newQueueRig(t)
	r.ready("one", "opus", domain.PriorityNormal)
	r.ready("two", "opus", domain.PriorityNormal)
	first := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	second := r.claim(r.two, ops.QueueClaim{Lane: new("opus")})
	for _, c := range []struct {
		name string
		in   ops.AttemptList
		want []uuid.UUID
	}{
		{"claimed by agent-2", ops.AttemptList{ClaimedBy: []string{"agent-2"}}, []uuid.UUID{second.Attempt.Attempt.ID}},
		{"held by agent-1 or agent-2, by the claim", ops.AttemptList{Holders: []string{"agent-1", "agent-2"}, Order: ops.AttemptOrderClaimed}, []uuid.UUID{first.Attempt.Attempt.ID, second.Attempt.Attempt.ID}},
		{"of another lane", ops.AttemptList{Lanes: []string{"sonnet"}}, nil},
	} {
		page, err := r.h.ListAttempts(r.ctx, r.one, c.in)
		var got []uuid.UUID
		for _, v := range page.Attempts {
			got = append(got, v.Attempt.ID)
		}
		if err != nil || len(got) != len(c.want) || (len(got) > 0 && got[0] != c.want[0]) {
			t.Errorf("%s: %v (error %v), want %v", c.name, got, err, c.want)
		}
	}
}

// readFailing is the memory store with one read readFailing, once switched on.
type readFailing struct {
	*memory.Store
	fail string
	on   *bool
}

func (f readFailing) breaks(name string) bool { return *f.on && f.fail == name }

func (f readFailing) Attempt(ctx context.Context, id uuid.UUID) (domain.Attempt, error) {
	if f.breaks("Attempt") {
		return domain.Attempt{}, errBroken
	}
	return f.Store.Attempt(ctx, id)
}

func (f readFailing) ListAttempts(ctx context.Context, q ops.AttemptQuery) ([]domain.Attempt, error) {
	if f.breaks("ListAttempts") {
		return nil, errBroken
	}
	return f.Store.ListAttempts(ctx, q)
}

func (f readFailing) Lanes(ctx context.Context) ([]domain.Lane, error) {
	if f.breaks("Lanes") {
		return nil, errBroken
	}
	return f.Store.Lanes(ctx)
}

func (f readFailing) ActorByHandle(ctx context.Context, handle string) (domain.Actor, error) {
	if f.breaks("ActorByHandle") {
		return domain.Actor{}, errBroken
	}
	return f.Store.ActorByHandle(ctx, handle)
}

func (f readFailing) Task(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	if f.breaks("Task") {
		return domain.Task{}, errBroken
	}
	return f.Store.Task(ctx, id)
}

func (f readFailing) Setting(ctx context.Context, key string) (json.RawMessage, error) {
	if f.breaks("Setting") {
		return nil, errBroken
	}
	return f.Store.Setting(ctx, key)
}

// TestAStoreFailureInAnAttemptReadIsAnInternalError: whichever store read fails, the read returns
// that error and not a refusal (PL-5).
func TestAStoreFailureInAnAttemptReadIsAnInternalError(t *testing.T) {
	for _, method := range []string{"Attempt", "ListAttempts", "Lanes", "ActorByHandle", "Task", "Setting"} {
		t.Run(method, func(t *testing.T) {
			broke := false
			h := harness.NewCore(t, func(p *ops.Ports) {
				store, _ := p.Tasks.(*memory.Store)
				f := readFailing{Store: store, fail: method, on: &broke}
				p.Attempts, p.Lanes, p.Actors, p.Tasks, p.Settings = f, f, f, f, f
			})
			r := &queueRig{h: h, ctx: context.Background(), t: t, one: domain.Caller{ActorID: harness.Agent(1).ID, Surface: domain.SurfaceAPI, RequestID: "r"}}
			if _, err := h.SaveLane(r.ctx, ownerOnUI, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "opus", Name: "Opus"}}); err != nil {
				t.Fatal(err)
			}
			r.ready("one", "opus", domain.PriorityNormal)
			got := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
			broke = true
			errs := []error{
				errOf(h.GetAttempt(r.ctx, r.one, got.Attempt.Attempt.ID.String())),
				errOf(h.ListAttempts(r.ctx, r.one, ops.AttemptList{Holders: []string{"agent-1"}})),
			}
			for _, err := range errs {
				if _, refused := domain.RefusalOf(err); refused {
					t.Errorf("a readFailing %s was answered as a refusal: %v", method, err)
				}
			}
			if errs[0] == nil && errs[1] == nil {
				t.Errorf("a readFailing %s was not reached", method)
			}
		})
	}
}
