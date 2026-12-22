package memory

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Run returns the run with id, or ops.ErrNotFound.
func (s *Store) Run(_ context.Context, id uuid.UUID) (domain.ScheduledRun, error) {
	return s.runWhere(func(r domain.ScheduledRun) bool { return r.ID == id })
}

// FindRun returns the reporter's run with the source and run id, or ops.ErrNotFound.
func (s *Store) FindRun(_ context.Context, reporter uuid.UUID, source, runID string) (domain.ScheduledRun, error) {
	return s.runWhere(func(r domain.ScheduledRun) bool { return sameRun(r, reporter, source, runID) })
}

func sameRun(r domain.ScheduledRun, reporter uuid.UUID, source, runID string) bool {
	return r.Reporter == reporter && r.Source == source && r.RunID == runID
}

func (s *Store) runWhere(match func(domain.ScheduledRun) bool) (domain.ScheduledRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.rows.runs, match); i >= 0 {
		return s.rows.runs[i], nil
	}
	return domain.ScheduledRun{}, ops.ErrNotFound
}

// PutRun keeps r. Like the database it refuses a second run of one reporter, source and run id,
// and leaves an ended run, or one with r's seq or a higher one, as it is.
func (s *Store) PutRun(_ context.Context, r domain.ScheduledRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.rows.runs {
		switch {
		case old.ID == r.ID && (old.EndedAt != nil || old.Seq >= r.Seq):
			return nil
		case old.ID == r.ID:
			r.Reporter, r.Source, r.RunID, r.Job = old.Reporter, old.Source, old.RunID, old.Job
			r.StartedAt, r.FirstReportedAt = old.StartedAt, old.FirstReportedAt
			s.rows.runs[i] = r
			return nil
		case sameRun(old, r.Reporter, r.Source, r.RunID):
			return fmt.Errorf("%w: run %s", ErrDuplicate, r.RunID)
		}
	}
	s.rows.runs = append(s.rows.runs, r)
	return nil
}

// ListRuns returns a page of runs, newest start first.
func (s *Store) ListRuns(_ context.Context, q ops.RunQuery) ([]domain.ScheduledRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []domain.ScheduledRun{}
	for _, r := range s.rows.runs {
		if runMatches(r, q) && (q.After == nil || newerRun(*q.After, r) < 0) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, newerRun)
	return out[:min(len(out), q.Limit)], nil
}

func runMatches(r domain.ScheduledRun, q ops.RunQuery) bool {
	return (q.Source == nil || r.Source == *q.Source) &&
		(len(q.States) == 0 || slices.Contains(q.States, r.State)) &&
		(q.EndedFrom == nil || (r.EndedAt != nil && !r.EndedAt.Before(*q.EndedFrom))) &&
		(q.EndedBefore == nil || (r.EndedAt != nil && r.EndedAt.Before(*q.EndedBefore)))
}

// newerRun orders runs by start and then id, the newest first.
func newerRun(a, b domain.ScheduledRun) int {
	return cmp.Or(b.StartedAt.Compare(a.StartedAt), bytes.Compare(b.ID[:], a.ID[:]))
}

// LastRunReport returns when the source, or any source, last had a report applied.
func (s *Store) LastRunReport(_ context.Context, source *string) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var last time.Time
	for _, r := range s.rows.runs {
		if (source == nil || r.Source == *source) && r.LastReportedAt.After(last) {
			last = r.LastReportedAt
		}
	}
	if last.IsZero() {
		return last, ops.ErrNotFound
	}
	return last, nil
}

// LockRuns does nothing: units of this store run one at a time.
func (s *Store) LockRuns(context.Context) error { return nil }
