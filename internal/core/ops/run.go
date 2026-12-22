package ops

import (
	"context"
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpRunReport records what a scheduler says of one of its runs (02#22). It touches no task,
// attempt or queue (RU-1).
const OpRunReport = "run.report"

// RunReportInput is what run.report takes: the report and the reason, which is checked and not kept:
// it is free text, an event's reason cannot be redacted, and every reader may list events (RU-7).
type RunReportInput struct {
	Report domain.RunReport `json:"report"`
	Reason *string          `json:"reason,omitempty"`
}

// RunReported is run.report's answer: the run as it now stands and what became of the report.
// Created says the report was the run's first.
type RunReported struct {
	Run     domain.ScheduledRun
	Verdict domain.RunVerdict
	Created bool
}

// ReportRun applies a report to the caller's run of that source and run id. A late, repeated or
// after-the-end report is answered with the stored run and changes nothing, so a scheduler may
// send its backlog in any order, as often as it likes, long after an idempotency key is forgotten.
func (c *Core) ReportRun(ctx context.Context, caller domain.Caller, in RunReportInput) (RunReported, error) {
	return write(ctx, c, caller, writeOp[RunReportInput, RunReported]{
		op: OpRunReport, in: in,
		validate: func(in RunReportInput) error {
			return errors.Join(domain.CheckRunReport(in.Report), domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in RunReportInput, now time.Time) (RunReported, []effect, error) {
			before, err := c.reportedRun(ctx, caller, in.Report)
			if err != nil {
				return RunReported{}, nil, err
			}
			after, verdict, err := domain.ApplyRunReport(before, in.Report, caller.ActorID, c.ports.IDs.New(), now)
			if err != nil || verdict != domain.RunApplied {
				return RunReported{Run: after, Verdict: verdict}, nil, err
			}
			if err := c.ports.Runs.PutRun(ctx, after); err != nil {
				return RunReported{}, nil, err
			}
			out := RunReported{Run: after, Verdict: verdict, Created: before == nil}
			changes := domain.RunChanges(before, after)
			if len(changes) == 0 {
				return out, nil, nil // still so: the report's age moves, the run does not
			}
			return out, []effect{{event: &domain.Event{
				Action: OpRunReport, Entity: domain.EntityRun, EntityID: after.ID, Changes: changes,
			}}}, nil
		},
	})
}

// reportedRun is the caller's stored run the report is about, under the runs' lock; nil when it is
// the first report of it.
func (c *Core) reportedRun(ctx context.Context, caller domain.Caller, in domain.RunReport) (*domain.ScheduledRun, error) {
	var r domain.ScheduledRun
	err := c.ports.Runs.LockRuns(ctx)
	if err == nil {
		r, err = c.ports.Runs.FindRun(ctx, caller.ActorID, in.Source, in.RunID)
	}
	if errors.Is(err, ErrNotFound) {
		return nil, nil //nolint:nilnil // no run yet is not an error: the report makes it
	}
	return &r, err
}
