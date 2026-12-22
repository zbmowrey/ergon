package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres/sqlcdb"
)

var _ ops.RunStore = (*Store)(nil)

// Run reads one run by its id, or returns ops.ErrNotFound.
func (s *Store) Run(ctx context.Context, id uuid.UUID) (domain.ScheduledRun, error) {
	return oneRun(s.q(ctx).GetRun(ctx, id))
}

// FindRun reads the reporter's run with the source and run id, or returns ops.ErrNotFound.
func (s *Store) FindRun(ctx context.Context, reporter uuid.UUID, source, runID string) (domain.ScheduledRun, error) {
	return oneRun(s.q(ctx).FindRun(ctx, sqlcdb.FindRunParams{Reporter: reporter, Source: source, RunID: runID}))
}

func oneRun(r sqlcdb.ScheduledRun, err error) (domain.ScheduledRun, error) {
	if errors.Is(err, sql.ErrNoRows) {
		err = ops.ErrNotFound
	}
	if err != nil {
		return domain.ScheduledRun{}, err
	}
	return runOf(r), nil
}

// PutRun writes a new run, or what a report changes of the stored one while it has not ended.
func (s *Store) PutRun(ctx context.Context, r domain.ScheduledRun) error {
	return s.q(ctx).PutRun(ctx, sqlcdb.PutRunParams{
		ID: r.ID, Reporter: r.Reporter, Source: r.Source, RunID: r.RunID, Seq: r.Seq, Job: r.Job, Title: nstr(r.Title),
		Model: nstr(r.Model), State: string(r.State), StartedAt: r.StartedAt, EndedAt: ntime(r.EndedAt),
		ObservedAt: r.ObservedAt, Outcome: nstr(r.Outcome), FirstReportedAt: r.FirstReportedAt, LastReportedAt: r.LastReportedAt,
	})
}

// ListRuns reads a page of runs, newest start first, in one statement.
func (s *Store) ListRuns(ctx context.Context, q ops.RunQuery) ([]domain.ScheduledRun, error) {
	p := sqlcdb.ListRunsParams{
		Source: nstr(q.Source), EndedFrom: ntime(q.EndedFrom), EndedBefore: ntime(q.EndedBefore),
		RowLimit: int32(min(q.Limit, domain.PageMax+1)), //nolint:gosec // at most PageMax and the one that tells of more
	}
	if len(q.States) > 0 {
		states := make([]string, len(q.States))
		for i, st := range q.States {
			states[i] = string(st)
		}
		p.States = sql.NullString{String: strings.Join(states, ","), Valid: true}
	}
	if q.After != nil {
		p.AfterAt, p.AfterID = ntime(&q.After.StartedAt), nuuid(&q.After.ID)
	}
	rows, err := s.q(ctx).ListRuns(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]domain.ScheduledRun, 0, len(rows))
	for _, r := range rows {
		out = append(out, runOf(r))
	}
	return out, nil
}

// LastRunReport reads when the source, or any source, last had a report applied.
func (s *Store) LastRunReport(ctx context.Context, source *string) (time.Time, error) {
	at, err := s.q(ctx).LastRunReport(ctx, nstr(source))
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ops.ErrNotFound
	}
	return at.UTC(), err
}

// LockRuns takes the runs' advisory lock until the transaction ends.
func (s *Store) LockRuns(ctx context.Context) error {
	return s.q(ctx).LockRuns(ctx)
}

func runOf(r sqlcdb.ScheduledRun) domain.ScheduledRun {
	return domain.ScheduledRun{
		ID: r.ID, Reporter: r.Reporter, FirstReportedAt: r.FirstReportedAt.UTC(), LastReportedAt: r.LastReportedAt.UTC(),
		Source: r.Source, RunID: r.RunID, Seq: r.Seq, Job: r.Job, Title: pstr[string](r.Title), Model: pstr[string](r.Model),
		State: domain.RunState(r.State), StartedAt: r.StartedAt.UTC(), EndedAt: ptime(r.EndedAt),
		ObservedAt: r.ObservedAt.UTC(), Outcome: pstr[string](r.Outcome),
	}
}
