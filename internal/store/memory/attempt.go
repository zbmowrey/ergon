package memory

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var (
	_ ops.AttemptStore = (*Store)(nil)
	_ ops.Queue        = (*Store)(nil)
)

// ErrOpenAttempt is the memory store's copy of the database's partial unique index (I-3).
var ErrOpenAttempt = errors.New("memory: the task has an open attempt already")

// InsertAttempt keeps a; a second attempt with its id, or a second open one of its task, is refused.
func (s *Store) InsertAttempt(_ context.Context, a domain.Attempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case slices.ContainsFunc(s.rows.attempts, func(k domain.Attempt) bool { return k.ID == a.ID }):
		return ErrDuplicate
	case a.Open() && slices.ContainsFunc(s.rows.attempts, func(k domain.Attempt) bool { return k.TaskID == a.TaskID && k.Open() }):
		return ErrOpenAttempt
	}
	s.rows.attempts = append(s.rows.attempts, a)
	return nil
}

// Attempt returns the attempt with id, or ops.ErrNotFound.
func (s *Store) Attempt(_ context.Context, id uuid.UUID) (domain.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.attemptAt(id); i >= 0 {
		return s.rows.attempts[i], nil
	}
	return domain.Attempt{}, ops.ErrNotFound
}

// UpdateAttempt writes what an attempt's life changes over the kept attempt with its id.
func (s *Store) UpdateAttempt(_ context.Context, a domain.Attempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.attemptAt(a.ID)
	if i < 0 {
		return ops.ErrNotFound
	}
	was := s.rows.attempts[i]
	a.TaskID, a.Number, a.ClaimedBy, a.Holder, a.AgentKind = was.TaskID, was.Number, was.ClaimedBy, was.Holder, was.AgentKind
	a.Lane, a.TaskLane, a.TaskVersionAtClaim, a.ContractSnapshot, a.ClaimedAt = was.Lane, was.TaskLane, was.TaskVersionAtClaim, was.ContractSnapshot, was.ClaimedAt
	s.rows.attempts = slices.Clone(s.rows.attempts) // the unit's saved copy shares the old array
	s.rows.attempts[i] = a
	return nil
}

// TaskAttempts returns one task's attempts by number.
func (s *Store) TaskAttempts(_ context.Context, task uuid.UUID) ([]domain.Attempt, error) {
	return s.attempts(func(a domain.Attempt) bool { return a.TaskID == task }, func(a, b domain.Attempt) int { return int(a.Number - b.Number) }), nil
}

// OpenAttempts returns the open attempts of the lanes named (every lane when nil), oldest claim first.
func (s *Store) OpenAttempts(_ context.Context, lanes []string) ([]domain.Attempt, error) {
	return s.attempts(func(a domain.Attempt) bool { return a.Open() && (lanes == nil || slices.Contains(lanes, a.Lane)) },
		func(a, b domain.Attempt) int { return a.ClaimedAt.Compare(b.ClaimedAt) }), nil
}

// ListAttempts returns the attempts the query keeps, oldest claim first.
func (s *Store) ListAttempts(_ context.Context, q ops.AttemptQuery) ([]domain.Attempt, error) {
	in := func(set []uuid.UUID, id uuid.UUID) bool { return set == nil || slices.Contains(set, id) }
	return s.attempts(func(a domain.Attempt) bool {
		return in(q.Tasks, a.TaskID) && in(q.Holders, a.Holder) && in(q.ClaimedBy, a.ClaimedBy) &&
			(q.Lanes == nil || slices.Contains(q.Lanes, a.Lane)) && (q.States == nil || slices.Contains(q.States, string(a.State))) &&
			(q.Outcomes == nil || (a.Outcome != nil && slices.Contains(q.Outcomes, string(*a.Outcome))))
	}, func(a, b domain.Attempt) int { return a.ClaimedAt.Compare(b.ClaimedAt) }), nil
}

// ExpiredAttempts returns the claimed or running attempts whose lease ran out by now, soonest first.
func (s *Store) ExpiredAttempts(_ context.Context, now time.Time, limit int) ([]domain.Attempt, error) {
	out := s.attempts(func(a domain.Attempt) bool {
		return (a.State == domain.AttemptClaimed || a.State == domain.AttemptRunning) && !a.LeaseExpiresAt.After(now)
	}, func(a, b domain.Attempt) int { return a.LeaseExpiresAt.Compare(*b.LeaseExpiresAt) })
	return out[:min(len(out), limit, domain.PageMax)], nil
}

// ClaimNext returns the first eligible task; units run one at a time here, so nothing is locked.
func (s *Store) ClaimNext(ctx context.Context, q ops.ClaimQuery) (uuid.UUID, error) {
	ids, _, err := s.EligibleTasks(ctx, q, 1)
	if err != nil || len(ids) == 0 {
		return uuid.Nil, errors.Join(err, ops.ErrNotFound)
	}
	return ids[0], nil
}

// EligibleTasks runs the domain's rule (CL-1) over the kept tasks, in the one order.
func (s *Store) EligibleTasks(_ context.Context, q ops.ClaimQuery, limit int) ([]uuid.UUID, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := domain.TaskSort{Key: domain.SortOrder}
	var tasks []domain.Task
	parents := s.parents() // once: asked per task, the scan made a peek's cost the square of the tasks
	for _, t := range s.rows.tasks {
		if t.DeletedAt == nil && t.Lane != nil && slices.Contains(q.Lanes, *t.Lane) && (q.AnyKind || domain.AgentKindFits(&t, q.AgentKind)) &&
			len(domain.NotEligibleBecause(&t, s.eligibilityFacts(t, parents, q.Approved), q.Now)) == 0 {
			tasks = append(tasks, t)
		}
	}
	slices.SortFunc(tasks, func(a, b domain.Task) int { return order.Compare(order.PositionOf(a), order.PositionOf(b)) })
	ids := []uuid.UUID{}
	for _, t := range tasks[:min(len(tasks), limit)] {
		ids = append(ids, t.ID)
	}
	return ids, len(tasks), nil
}

// parents is the ids of the tasks that have children; the caller holds mu.
func (s *Store) parents() map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, c := range s.rows.tasks {
		if c.ParentID != nil {
			out[*c.ParentID] = true
		}
	}
	return out
}

// eligibilityFacts reads what CL-1 needs beyond t's row; the caller holds mu.
func (s *Store) eligibilityFacts(t domain.Task, parents map[uuid.UUID]bool, approval bool) domain.EligibilityFacts {
	f := domain.EligibilityFacts{HasChildren: parents[t.ID], Approval: approval}
	for _, l := range s.rows.links {
		if l.From == t.ID && l.Kind == domain.LinkDependsOn {
			f.Dependencies = append(f.Dependencies, s.rows.tasks[l.To].Status)
		}
	}
	for _, l := range s.rows.lanes {
		f.LaneArchived = f.LaneArchived || (l.Key == *t.Lane && l.ArchivedAt != nil)
	}
	return f
}

func (s *Store) attempts(keep func(domain.Attempt) bool, order func(a, b domain.Attempt) int) []domain.Attempt {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.Attempt{}
	for _, a := range s.rows.attempts {
		if keep(a) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, order)
	return out
}

func (s *Store) attemptAt(id uuid.UUID) int {
	return slices.IndexFunc(s.rows.attempts, func(a domain.Attempt) bool { return a.ID == id })
}
