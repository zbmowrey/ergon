package ops_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// expiryRig is the queue rig with the core's LeaseExpired hook recording each lane state.
func expiryRig(t *testing.T) (*queueRig, *[]string) {
	t.Helper()
	var states []string
	r := &queueRig{
		h:   harness.NewCore(t, func(p *ops.Ports) { p.LeaseExpired = func(s string) { states = append(states, s) } }),
		ctx: context.Background(), t: t,
		one: domain.Caller{ActorID: harness.Agent(1).ID, Surface: domain.SurfaceAPI, RequestID: "r"},
		two: domain.Caller{ActorID: harness.Agent(2).ID, Surface: domain.SurfaceMCP, RequestID: "r"},
	}
	r.started = r.h.Clock.Now()
	if _, err := r.h.SaveLane(r.ctx, ownerOnUI, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "opus", Name: "Opus"}}); err != nil {
		t.Fatal(err)
	}
	return r, &states
}

// F-07, FX-30, S-19 AC3/AC4: an expiry with a lane-mate heartbeating is lane_live; the whole lane
// silent (the consumer machine asleep) is lane_quiet.
func TestS19_AC3LeaseExpiriesAreLabelledByTheLanesState(t *testing.T) {
	r, states := expiryRig(t)
	r.ready("a", "opus", domain.PriorityNormal)
	r.ready("b", "opus", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	b := r.claim(r.two, ops.QueueClaim{Lane: new("opus")})
	_ = a
	r.h.Clock.Advance(25 * time.Minute)
	if _, err := r.beat(r.two, *b.Attempt); err != nil {
		t.Fatal(err)
	}
	r.h.Clock.Advance(6 * time.Minute) // a's lease ran out at 30; b beat 6 minutes ago, inside late_after (10)
	if n := r.sweep(); n != 1 {
		t.Fatalf("the sweep ended %d, want 1", n)
	}
	if want := []string{ops.LaneLive}; !slices.Equal(*states, want) {
		t.Fatalf("a lane-mate was beating: %v, want %v", *states, want)
	}

	// Now nobody beats: b's lease runs out with the lane silent.
	r.h.Clock.Advance(40 * time.Minute)
	if n := r.sweep(); n != 1 {
		t.Fatalf("the second sweep ended %d, want 1", n)
	}
	if want := []string{ops.LaneLive, ops.LaneQuiet}; !slices.Equal(*states, want) {
		t.Errorf("a silent lane: %v, want %v", *states, want)
	}
}

// failingLanes reads lanes as the store does until its n-th read, then fails.
type failingLanes struct {
	ops.LaneStore
	reads, failFrom int
}

func (f *failingLanes) Lanes(ctx context.Context) ([]domain.Lane, error) {
	f.reads++
	if f.reads >= f.failFrom {
		return nil, errors.New("lanes unavailable")
	}
	return f.LaneStore.Lanes(ctx)
}

// failingOpen fails the read of a lane's open attempts.
type failingOpen struct{ ops.AttemptStore }

func (failingOpen) OpenAttempts(context.Context, []string) ([]domain.Attempt, error) {
	return nil, errors.New("attempts unavailable")
}

// A store that fails while the sweep labels an expiry stops the sweep with that error and ends
// nothing: the lease stays open for the next sweep.
func TestS19_ASweepThatCannotLabelAnExpiryEndsNothing(t *testing.T) {
	for name, change := range map[string]func(*ops.Ports){
		"lane read": nil, // wired below: the lane store fails from the labelling's read on
		"open read": func(p *ops.Ports) { p.Attempts = failingOpen{p.Attempts} },
	} {
		t.Run(name, func(t *testing.T) {
			var laneFail *failingLanes
			h := harness.NewCore(t, func(p *ops.Ports) {
				if change == nil {
					laneFail = &failingLanes{LaneStore: p.Lanes, failFrom: 1 << 30}
					p.Lanes = laneFail
					return
				}
				change(p)
			})
			r := &queueRig{
				h: h, ctx: context.Background(), t: t, started: h.Clock.Now(),
				one: domain.Caller{ActorID: harness.Agent(1).ID, Surface: domain.SurfaceAPI, RequestID: "r"},
			}
			if _, err := r.h.SaveLane(r.ctx, ownerOnUI, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "opus", Name: "Opus"}}); err != nil {
				t.Fatal(err)
			}
			r.ready("a", "opus", domain.PriorityNormal)
			r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
			r.h.Clock.Advance(31 * time.Minute)
			if laneFail != nil {
				laneFail.failFrom = laneFail.reads + 2 // the sweep's own read, then the labelling's fails
			}
			if n, err := r.h.SweepLeases(r.ctx, r.started); err == nil || n != 0 {
				t.Errorf("the sweep ended %d with error %v, want 0 and an error", n, err)
			}
		})
	}
}

// A whole lane asleep: every expiry in one sweep is lane_quiet.
func TestS19_AC4ASleepingLaneExpiresQuiet(t *testing.T) {
	r, states := expiryRig(t)
	r.ready("a", "opus", domain.PriorityNormal)
	r.ready("b", "opus", domain.PriorityNormal)
	r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.claim(r.two, ops.QueueClaim{Lane: new("opus")})
	r.h.Clock.Advance(31 * time.Minute)
	if n := r.sweep(); n != 2 {
		t.Fatalf("the sweep ended %d, want 2", n)
	}
	if want := []string{ops.LaneQuiet, ops.LaneQuiet}; !slices.Equal(*states, want) {
		t.Errorf("a sleeping lane: %v, want %v", *states, want)
	}
}
