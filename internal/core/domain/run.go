package domain

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// RunState is where a scheduled run stands, as its scheduler last said (02#22).
type RunState string

// The run states. The last four are ends: a run that has one keeps it (RU-4).
const (
	RunRunning   RunState = "running"
	RunWaiting   RunState = "waiting"
	RunSucceeded RunState = "succeeded"
	RunFailed    RunState = "failed"
	RunCancelled RunState = "cancelled"
	RunLost      RunState = "lost"
)

// RunStates returns every run state, in the enum's order.
func RunStates() []RunState {
	return []RunState{RunRunning, RunWaiting, RunSucceeded, RunFailed, RunCancelled, RunLost}
}

// Ended reports whether s is an end.
func (s RunState) Ended() bool {
	return s != RunRunning && s != RunWaiting && slices.Contains(RunStates(), s)
}

// The names of a run's fields that others do not share.
const (
	fieldJob   = "job"
	fieldModel = "model"
)

// The limits of a run report's texts, in characters.
const (
	RunIDMax    = 200
	RunModelMax = 100
)

// RunReport is what a scheduler says of one of its runs: everything it knows, each time, so a
// report that is lost costs nothing once a later one arrives (RU-2). Source names the
// scheduler's instance and RunID the run in it; Seq rises with every new report of the run.
type RunReport struct {
	Source     string     `json:"source"`
	RunID      string     `json:"run_id"`
	Seq        int64      `json:"seq"`
	Job        string     `json:"job"`
	Title      *string    `json:"title,omitempty"`
	Model      *string    `json:"model,omitempty"`
	State      RunState   `json:"state"`
	StartedAt  time.Time  `json:"started_at"`
	EndedAt    *time.Time `json:"ended_at,omitempty"`
	ObservedAt time.Time  `json:"observed_at"`
	Outcome    *string    `json:"outcome,omitempty"`
}

// ScheduledRun is a run as last reported. It is a record beside the tasks: never an attempt, never
// claimed, and in no count of the queue (RU-1). The two reported times are Ergon's clock, so the
// age of a report does not hang on the scheduler's.
type ScheduledRun struct {
	ID       uuid.UUID
	Reporter uuid.UUID
	RunReport
	FirstReportedAt time.Time
	LastReportedAt  time.Time
}

// RunVerdict is what became of a report.
type RunVerdict string

// The verdicts: only an applied report changed the run.
const (
	RunApplied   RunVerdict = "applied"
	RunDuplicate RunVerdict = "duplicate"
	RunStale     RunVerdict = "stale"
	RunEnded     RunVerdict = "ended"
)

// CheckRunReport is the pure validation of run.report's input.
func CheckRunReport(in RunReport) error {
	var p problems
	if !SlugValid(in.Source) {
		p.add("source", bad(FieldMalformed, slugRule))
	}
	p.add("run_id", runIDProblem(in.RunID))
	if in.Seq < 1 {
		p.add("seq", bad(FieldOutOfRange, "must be at least 1"))
	}
	p.add("job", lineProblem(&in.Job, TitleMax))
	p.add("title", lineProblem(in.Title, TitleMax))
	p.add("model", lineProblem(in.Model, RunModelMax))
	p.add("outcome", lineProblem(in.Outcome, LineMax))
	if !slices.Contains(RunStates(), in.State) {
		p.add("state", bad(FieldNotAllowed, "must be one of running, waiting, succeeded, failed, cancelled, lost"))
	}
	p.runTimes(in)
	return p.refusal("run report")
}

func runIDProblem(id string) issue {
	switch {
	case id == "":
		return bad(FieldRequired, "is required")
	case len(id) > RunIDMax:
		return tooLong(RunIDMax, "is longer than %d characters")
	case strings.ContainsFunc(id, func(r rune) bool { return r <= ' ' || r > '~' }):
		return bad(FieldMalformed, "must be printable ASCII without spaces")
	}
	return issue{}
}

// runTimes checks the order start, end, observation, and that an end time goes with an end.
func (p *problems) runTimes(in RunReport) {
	found := len(*p)
	p.add("started_at", timeProblem(in.StartedAt))
	p.add("observed_at", timeProblem(in.ObservedAt))
	if in.EndedAt != nil {
		p.add("ended_at", timeProblem(*in.EndedAt))
	}
	if len(*p) > found {
		return // the order of times that cannot be stored says nothing more
	}
	if in.StartedAt.IsZero() {
		p.add("started_at", bad(FieldRequired, "is required"))
	}
	switch {
	case in.EndedAt == nil && in.State.Ended():
		p.add("ended_at", bad(FieldRequired, "is required once the run has ended"))
	case in.EndedAt != nil && !in.State.Ended():
		p.add("ended_at", bad(FieldNotAllowed, "must be null until the run has ended"))
	case in.EndedAt != nil && in.EndedAt.Before(in.StartedAt):
		p.add("ended_at", bad(FieldOutOfRange, "is before started_at"))
	}
	switch {
	case in.ObservedAt.IsZero():
		p.add("observed_at", bad(FieldRequired, "is required"))
	case in.ObservedAt.Before(in.StartedAt) || (in.EndedAt != nil && in.ObservedAt.Before(*in.EndedAt)):
		p.add("observed_at", bad(FieldOutOfRange, "is before a time the report states"))
	}
}

// ApplyRunReport is the run after a checked report by reporter, at now, and what became of the
// report. A nil before is a run not heard of, which takes id. Order is by seq and not by arrival:
// an older report is stale (RU-3), and nothing moves a run that has ended (RU-4). The same seq
// with other content, or a run id whose job or start differs, is refused: two schedulers share
// one source, or a run id was used twice (RU-5).
func ApplyRunReport(before *ScheduledRun, in RunReport, reporter, id uuid.UUID, now time.Time) (ScheduledRun, RunVerdict, error) {
	in = in.stored()
	if before != nil {
		in = in.keepRedacted(before.RunReport)
	}
	if before == nil {
		now = StorageTime(now)
		return ScheduledRun{ID: id, Reporter: reporter, RunReport: in, FirstReportedAt: now, LastReportedAt: now}, RunApplied, nil
	}
	switch {
	case in.Job != before.Job || !in.StartedAt.Equal(before.StartedAt):
		return ScheduledRun{}, "", runConflict(in, "names a run with another job or start; is the source or the run id used twice?")
	case in.Seq < before.Seq:
		return *before, RunStale, nil
	case in.Seq == before.Seq && !in.same(before.RunReport):
		return ScheduledRun{}, "", runConflict(in, "was reported before with this seq and other content")
	case in.Seq == before.Seq:
		return *before, RunDuplicate, nil
	case before.State.Ended():
		return *before, RunEnded, nil
	}
	after := *before
	after.RunReport, after.LastReportedAt = in, StorageTime(now)
	return after, RunApplied, nil
}

func runConflict(in RunReport, problem string) error {
	return &RefusalError{Code: CodeIdempotencyConflict, Detail: "run " + in.RunID + " of " + in.Source + " " + problem}
}

// stored is the report with its times as the store keeps them: UTC, to the microsecond.
func (r RunReport) stored() RunReport {
	r.StartedAt, r.ObservedAt = StorageTime(r.StartedAt), StorageTime(r.ObservedAt)
	if r.EndedAt != nil {
		r.EndedAt = new(StorageTime(*r.EndedAt))
	}
	return r
}

// same reports whether two stored reports of one seq say the same.
func (r RunReport) same(o RunReport) bool {
	was := runRow(o)
	return len(rowChanges(&was, runRow(r))) == 0 && r.ObservedAt.Equal(o.ObservedAt)
}

// keepRedacted is the report with the marker in every text the owner redacted on the stored run was,
// so no later report brings the text back or, for the job, reads as another run (RU-7).
func (r RunReport) keepRedacted(was RunReport) RunReport {
	if was.Job == RedactedMarker {
		r.Job = was.Job
	}
	now, old := redactableRunFields(&r), redactableRunFields(&was)
	for name, p := range old {
		if *p != nil && **p == RedactedMarker {
			*now[name] = *p
		}
	}
	return r
}

// RunChanges is what an event about a run records (E-1): the fields that differ. The seq and the
// report's times are not among them, so a report that only says "still so" writes no event. Nor are
// the title and the outcome: they are free text, and every reader may list events (RU-7).
func RunChanges(before *ScheduledRun, after ScheduledRun) []Change {
	now := runRow(after.RunReport)
	now.names = slices.DeleteFunc(now.names, func(n string) bool { return n == fieldTitle || n == fieldOutcome })
	if before == nil {
		return rowChanges(nil, now)
	}
	was := runRow(before.RunReport)
	return rowChanges(&was, now)
}

func runRow(r RunReport) row {
	return row{
		names: []string{"source", "run_id", fieldJob, fieldTitle, fieldModel, fieldState, "started_at", "ended_at", fieldOutcome},
		values: map[string]any{
			"source": r.Source, "run_id": r.RunID, fieldJob: r.Job, fieldTitle: optional(r.Title), fieldModel: optional(r.Model),
			fieldState: string(r.State), "started_at": r.StartedAt, "ended_at": optional(r.EndedAt), fieldOutcome: optional(r.Outcome),
		},
	}
}
