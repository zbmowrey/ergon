package ops

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpRunList reads a page of the scheduled runs (02#22).
const OpRunList = "run.list"

// RunList is what run.list takes: the source and states to keep (all when none), when the runs
// ended, the cursor (the id of the last run of the page before) and how many (0: PageDefault).
type RunList struct {
	Source                 *string
	States                 []domain.RunState
	EndedFrom, EndedBefore *time.Time
	Cursor                 string
	Limit                  int
}

// RunPage is a page of runs, newest start first; More says that older ones were left out. AsOf is
// Ergon's clock at the read, and LastReport when the source, or any, last had a report applied
// whatever the other filters keep; nil when it never had one (RU-6).
type RunPage struct {
	Runs       []domain.ScheduledRun
	More       bool
	AsOf       time.Time
	LastReport *time.Time
}

// ListRuns is run.list.
func (c *Core) ListRuns(ctx context.Context, caller domain.Caller, in RunList) (RunPage, error) {
	return read(ctx, c, caller, OpRunList, func(ctx context.Context) (RunPage, error) {
		limit, err := Page{Limit: in.Limit}.check()
		if err == nil {
			err = checkRunStates(in.States)
		}
		if err != nil {
			return RunPage{}, err
		}
		after, err := c.runCursor(ctx, in.Cursor)
		if err != nil {
			return RunPage{}, err
		}
		rows, err := c.ports.Runs.ListRuns(ctx, RunQuery{
			Source: in.Source, States: in.States, EndedFrom: in.EndedFrom, EndedBefore: in.EndedBefore, After: after, Limit: limit + 1,
		})
		if err != nil {
			return RunPage{}, err
		}
		out := RunPage{Runs: rows[:min(len(rows), limit)], More: len(rows) > limit, AsOf: c.now()}
		last, err := c.ports.Runs.LastRunReport(ctx, in.Source)
		switch {
		case errors.Is(err, ErrNotFound):
			return out, nil
		case err != nil:
			return RunPage{}, err
		}
		out.LastReport = &last
		return out, nil
	})
}

func checkRunStates(states []domain.RunState) error {
	if !slices.ContainsFunc(states, func(s domain.RunState) bool { return !slices.Contains(domain.RunStates(), s) }) {
		return nil
	}
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: filterNotValid, Fields: []domain.FieldProblem{
		{Field: "state", Code: domain.FieldNotAllowed, Problem: "must be any of running, waiting, succeeded, failed, cancelled, lost"},
	}}
}

// runCursor is the run a page continues after: cursor is its id.
func (c *Core) runCursor(ctx context.Context, cursor string) (*domain.ScheduledRun, error) {
	if cursor == "" {
		return nil, nil //nolint:nilnil // no cursor is the first page
	}
	id, err := uuid.Parse(cursor)
	if err == nil {
		var r domain.ScheduledRun
		if r, err = c.ports.Runs.Run(ctx, id); err == nil {
			return &r, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	return nil, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: pageNotValid, Fields: []domain.FieldProblem{
		{Field: fieldCursor, Code: domain.FieldMalformed, Problem: "must be the next_cursor of a page of runs"},
	}}
}
