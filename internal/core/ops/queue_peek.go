package ops

import (
	"context"
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// QueuePeek is what queue.peek takes: a lane (every lane that gives claims when nil, C-17), whether
// its accepts_from counts (LN-2), and how many next tasks to show per lane.
type QueuePeek struct {
	Lane            *string `json:"lane,omitempty"`
	IncludeAccepted bool    `json:"include_accepted,omitempty"`
	Limit           int     `json:"limit,omitempty"`
}

// LanePeek is one lane's queue: how many tasks are eligible, the next ones in pull order, and the
// open attempts claimed in the lane with their lease state.
type LanePeek struct {
	Lane          string        `json:"lane"`
	EligibleCount int           `json:"eligible_count"`
	Counts        LaneCounts    `json:"counts"`
	Next          []domain.Task `json:"next"`
	OpenAttempts  []AttemptView `json:"open_attempts"`
}

// LaneCounts is what C-17 asks of a lane: tasks ready to claim, ready but waiting on a dependency or
// a time, held by a worker (claimed or in progress), waiting for the owner, and the age of the oldest
// task that can be claimed now (nil when none). Tasks of lane `any` count in every lane (LN-1).
type LaneCounts struct {
	Ready           int    `json:"ready"`
	Waiting         int    `json:"waiting"`
	Claimed         int    `json:"claimed"`
	NeedsOwner      int    `json:"needs_owner"`
	OldestReadySecs *int64 `json:"oldest_ready_age_seconds"`
}

// PeekQueue is queue.peek (02#16.3): what a claim would take, claiming nothing. Eligibility leaves
// out the parts that depend on who asks (02#15 eligible): any agent kind counts.
func (c *Core) PeekQueue(ctx context.Context, caller domain.Caller, in QueuePeek) ([]LanePeek, error) {
	return read(ctx, c, caller, OpQueuePeek, func(ctx context.Context) ([]LanePeek, error) {
		limit, err := peekLimit(in.Limit)
		if err != nil {
			return nil, err
		}
		lanes, err := c.peekLanes(ctx, in.Lane)
		if err != nil {
			return nil, err
		}
		now := c.now()
		out := make([]LanePeek, 0, len(lanes))
		for _, l := range lanes {
			p, err := c.peekLane(ctx, l, in.IncludeAccepted, limit, now)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		return out, nil
	})
}

func peekLimit(n int) (int, error) {
	switch {
	case n == 0:
		return PeekDefault, nil
	case n < 1 || n > PeekMax:
		return 0, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the peek is not valid", Fields: []domain.FieldProblem{
			{Field: "limit", Code: domain.FieldOutOfRange, Problem: "must be from 1 to 20"},
		}}
	}
	return n, nil
}

// peekLanes is the lane asked for (refused as a claim's would be), or every lane that gives claims.
func (c *Core) peekLanes(ctx context.Context, key *string) ([]domain.Lane, error) {
	if key != nil {
		l, err := c.claimLane(ctx, key)
		if err != nil {
			return nil, err
		}
		return []domain.Lane{*l}, nil
	}
	all, err := c.ports.Lanes.Lanes(ctx)
	out := make([]domain.Lane, 0, len(all))
	for _, l := range all {
		if l.ArchivedAt == nil {
			out = append(out, l)
		}
	}
	return out, err
}

func (c *Core) peekLane(ctx context.Context, l domain.Lane, includeAccepted bool, limit int, now time.Time) (LanePeek, error) {
	lanes := []string{l.Key, domain.LaneAny}
	if includeAccepted {
		lanes = append(lanes, l.AcceptsFrom...)
	}
	q := ClaimQuery{Lanes: lanes, AnyKind: true, Now: now, Approved: c.ports.PasskeyRequired}
	ids, n, err := c.ports.Queue.EligibleTasks(ctx, q, limit)
	if err != nil {
		return LanePeek{}, err
	}
	p := LanePeek{Lane: l.Key, EligibleCount: n, Next: []domain.Task{}, OpenAttempts: []AttemptView{}}
	for _, id := range ids {
		t, terr := c.task(ctx, id.String())
		if terr != nil {
			return LanePeek{}, terr
		}
		p.Next = append(p.Next, t)
	}
	open, err := c.ports.Attempts.OpenAttempts(ctx, []string{l.Key})
	if err != nil {
		return LanePeek{}, err
	}
	terms, err := c.leaseTerms(ctx, l.Key)
	for _, a := range open {
		p.OpenAttempts = append(p.OpenAttempts, c.attemptView(ctx, a, now, terms))
	}
	var cerr error
	p.Counts, cerr = c.laneCounts(ctx, q, n)
	return p, errors.Join(err, cerr)
}
