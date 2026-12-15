package ops

import (
	"context"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpLeaseSweep ends the attempts whose lease ran out (CL-8: T-08, T-09). Only Ergon calls it, from
// the lease-sweep tick (AR-10): it is on no surface and not in the catalogue.
const OpLeaseSweep = domain.OpLeaseSweep

// SweepBatch is how many expired attempts one sweep reads; the next sweep takes the rest.
const SweepBatch = 100

// SweepLeases is lease.sweep: each attempt whose lease ran out ends as expired, and its task goes
// back to ready, or to blocked once it has had lease.max_expired_attempts expired attempts. Each
// attempt ends in a unit of its own under its task's lock, so however many sweeps run, an attempt
// ends once. For one heartbeat interval after startedAt (Ergon started) it ends nothing, so leases
// that ran out while Ergon was down are renewed by their holders first (AR-10). It returns how
// many attempts it ended.
func (c *Core) SweepLeases(ctx context.Context, startedAt time.Time) (int, error) {
	terms, err := c.leaseTerms(ctx, "")
	if err != nil {
		return 0, err
	}
	now := c.now()
	if now.Before(startedAt.Add(terms.heartbeat)) {
		return 0, nil
	}
	expired, err := c.ports.Attempts.ExpiredAttempts(ctx, now, SweepBatch)
	if err != nil {
		return 0, err
	}
	ended := 0
	for _, a := range expired {
		done, err := c.sweepOne(ctx, a)
		if err != nil {
			return ended, err
		}
		if done {
			ended++
		}
	}
	return ended, nil
}

// sweepOne ends one attempt if, under its task's lock, it is still open with its lease run out.
func (c *Core) sweepOne(ctx context.Context, found domain.Attempt) (bool, error) {
	system := domain.Caller{ActorID: domain.SystemActorID(), Surface: domain.SurfaceSystem, RequestID: "lease-sweep"}
	var (
		ended   bool
		signals []Signal
	)
	err := c.ports.Unit.Do(ctx, func(ctx context.Context) error {
		ended, signals = false, nil
		now := c.now()
		t, err := c.ports.Tasks.TaskForUpdate(ctx, found.TaskID)
		if err != nil {
			return err
		}
		a, err := c.ports.Attempts.Attempt(ctx, found.ID)
		if err != nil || a.LeaseStateAt(now, 0) != domain.LeaseExpired {
			return err // ended, renewed or waiting since it was read
		}
		effects, err := c.expire(ctx, t, a, now)
		if err != nil {
			return err
		}
		signals, err = c.record(ctx, system, effects, now)
		ended = err == nil
		return err
	})
	if err == nil && len(signals) > 0 {
		c.ports.Signals.Committed(ctx, signals)
	}
	return ended, err
}

// expire is T-08 or T-09 for one attempt, by the system actor.
func (c *Core) expire(ctx context.Context, t domain.Task, a domain.Attempt, now time.Time) ([]effect, error) {
	terms, err := c.leaseTerms(ctx, a.TaskLane)
	if err != nil {
		return nil, err
	}
	all, err := c.ports.Attempts.TaskAttempts(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	n := int64(1) // this one
	for _, x := range all {
		if x.ID != a.ID && x.Outcome != nil && *x.Outcome == domain.OutcomeExpired {
			n++
		}
	}
	h := &held{task: t, attempt: a, before: t, terms: terms}
	h.attempt.End(domain.OutcomeExpired, domain.SystemActorID(), nil, now)
	return h.move(ctx, c, domain.Move{Op: OpLeaseSweep, Exhausted: n >= terms.maxExpired}, now)
}
