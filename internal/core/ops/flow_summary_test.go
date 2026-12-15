package ops_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// W6-04 (07#10; O-09 criterion 1; O-08 criterion 4, core): flow.summary counts the open tasks by
// status, lane, group and flag, counts slow, stuck and waiting on the owner, and lists the tasks
// that need attention, stuck first.
func TestFlowSummaryCountsTheOpenTasksAndWhatNeedsAttention(t *testing.T) {
	r := newQueueRig(t)
	old, err := r.h.CreateTask(r.ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": "old", "goal": "g", "lane": "sonnet"}})
	if err != nil {
		t.Fatal(err)
	}
	r.h.Clock.Advance(72 * time.Hour)
	quiet := r.ready("quiet one", "opus", domain.PriorityNormal)
	r.ready("busy one", "sonnet", domain.PriorityNormal)
	a := r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	if _, qerr := r.h.AskQuestion(r.ctx, r.one, ops.QuestionAsk{Task: quiet.Key, Attempt: new(a.Attempt.Attempt.ID.String()), Question: domain.QuestionInput{Body: new("Which way?"), Blocking: new(false)}}); qerr != nil {
		t.Fatal(qerr)
	}
	r.h.Clock.Advance(14 * time.Minute)

	got, err := r.h.SummarizeFlow(r.ctx, ownerOnUI, ops.FlowQuery{})
	if err != nil {
		t.Fatal(err)
	}
	checkCounts(t, got)
	if keys := rowKeys(got.Attention); !slices.Equal(keys, []string{quiet.Key, old.Key}) {
		t.Errorf("attention %v; want the stuck one, then the slow one", keys)
	}
	if msg := got.Attention[1].Flags.Flags[0].Message; msg != "inbox 3 d, slow after 2 d (default threshold)" {
		t.Errorf("the slow one says %q", msg)
	}
	one, err := r.h.SummarizeFlow(r.ctx, ownerOnUI, ops.FlowQuery{Attention: 1, Filter: domain.TaskFilter{Lanes: []string{"opus"}}})
	if err != nil || len(one.ByStatus) != 1 || !slices.Equal(rowKeys(one.Attention), []string{quiet.Key}) {
		t.Errorf("one row, lane opus: %+v (error %v)", one, err)
	}
}

// checkCounts checks the counts of the summary's three tasks: an old inbox task (slow), a stalled
// claim with a question open (stuck, waiting on the owner) and a fresh ready one.
func checkCounts(t *testing.T, got ops.FlowSummary) {
	t.Helper()
	if want := map[domain.Status]int{domain.StatusInbox: 1, domain.StatusReady: 1, domain.StatusClaimed: 1}; !maps.Equal(got.ByStatus, want) {
		t.Errorf("by status %v; want %v", got.ByStatus, want)
	}
	if !maps.Equal(got.ByLane["sonnet"], map[domain.Status]int{domain.StatusInbox: 1, domain.StatusReady: 1}) || !maps.Equal(got.ByLane["opus"], map[domain.Status]int{domain.StatusClaimed: 1}) {
		t.Errorf("by lane %v", got.ByLane)
	}
	if want := map[domain.StatusGroup]int{domain.GroupBacklog: 1, domain.GroupQueued: 1, domain.GroupActive: 1}; !maps.Equal(got.ByGroup, want) {
		t.Errorf("by group %v; want %v", got.ByGroup, want)
	}
	if want := map[domain.FlagCode]int{domain.FlagHeartbeatLate: 1, domain.FlagNotStarted: 1, domain.FlagAging: 1}; !maps.Equal(got.ByFlag, want) {
		t.Errorf("by flag %v; want %v", got.ByFlag, want)
	}
	if got.Stuck != 1 || got.Slow != 1 || got.WaitingOnOwner != 1 {
		t.Errorf("stuck %d, slow %d, waiting on owner %d; want 1, 1, 1", got.Stuck, got.Slow, got.WaitingOnOwner)
	}
	if a := got.Aging[domain.StatusInbox]; a.Slow != 48*time.Hour || !a.DefaultSlow {
		t.Errorf("inbox thresholds in use %+v; want the fixed 2 d, as the default", a)
	}
}

func rowKeys(rows []ops.FlowRow) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Task.Key)
	}
	return out
}

func TestFlowSummaryRefusesWhatItCannotAnswer(t *testing.T) {
	r := newQueueRig(t)
	for name, c := range map[string]struct {
		caller domain.Caller
		in     ops.FlowQuery
		code   domain.Code
	}{
		"too many rows":            {ownerOnUI, ops.FlowQuery{Attention: ops.FlowAttentionMax + 1}, domain.CodeValidationFailed},
		"too long a period":        {ownerOnUI, ops.FlowQuery{Days: ops.FlowPeriodMax + 1}, domain.CodeValidationFailed},
		"deleted without admin":    {r.one, ops.FlowQuery{Filter: domain.TaskFilter{Deleted: domain.DeletedInclude}}, domain.CodeForbidden},
		"an actor nobody knows of": {domain.Caller{ActorID: uuid.Nil, Surface: domain.SurfaceUI}, ops.FlowQuery{}, domain.CodeForbidden},
	} {
		_, err := r.h.SummarizeFlow(r.ctx, c.caller, c.in)
		wantCode(t, name, err, c.code)
	}
}

// E6.2 holds through the operation (W6-04): E6.2's history, stored as tasks and status events,
// gives flow.summary the numbers its golden was worked by hand to (W6-02's testdata/e62.golden).
func TestE62HoldsThroughFlowSummary(t *testing.T) {
	h, ctx := harness.NewCore(t), context.Background()
	if _, err := h.SetSetting(ctx, ownerOnUI, ops.SettingSetInput{Key: "instance.time_zone", Value: []byte(`"America/Toronto"`)}); err != nil {
		t.Fatal(err)
	}
	names := seedE62(t, h)
	h.Clock.Advance(torontoAt(t, "2026-12-05 10:00").Sub(h.Clock.Now()))
	got, err := h.SummarizeFlow(ctx, ownerOnUI, ops.FlowQuery{Days: 3, From: new(torontoAt(t, "2026-12-01 00:00"))})
	if err != nil || got.Period == nil {
		t.Fatalf("flow.summary: %+v (error %v)", got.Period, err)
	}
	p := got.Period
	letters := func(keys []string) []string { return slices.Sorted(slices.Values(mapKeys(keys, names))) }
	for what, c := range map[string]struct{ got, want []string }{
		"done":                      {letters(p.Done), []string{"A", "B", "C", "F", "H"}},
		"dropped":                   {letters(p.Dropped), []string{"D"}},
		"closed without an attempt": {letters(p.ClosedWithoutAttempt), []string{"C"}},
		"day 1 done":                {letters(p.Days[0].Done), []string{"A", "C"}},
		"day 3 done":                {letters(p.Days[2].Done), []string{"B", "F", "H"}},
		"day 3 wip":                 {letters(p.Days[2].WIP), []string{"E", "G"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: %v; want %v (E6.2)", what, c.got, c.want)
		}
	}
	checkE62Stats(t, p)
	working, err := h.SummarizeFlow(ctx, ownerOnUI, ops.FlowQuery{Days: 3, Filter: domain.TaskFilter{Statuses: []domain.Status{domain.StatusInProgress}}})
	if err != nil || working.Period == nil || len(working.Period.Done) != 0 || working.Period.WIPNow[domain.StatusInProgress] != 1 {
		t.Errorf("in progress only, the last 3 days: %+v (error %v); want no closed task read, E alone", working.Period, err)
	}
}

// checkE62Stats checks the percentiles of E6.2's golden.
func checkE62Stats(t *testing.T, p *flow.Summary) {
	t.Helper()
	if p.Lead.N != 5 || p.Lead.Median != 4*time.Hour || p.Lead.P85 != 72*time.Hour+15*time.Minute || !p.Cycle.TooFew || p.Cycle.N != 4 {
		t.Errorf("lead %+v, cycle %+v; want n 5, 4h, 72h15m and too few (n = 4)", p.Lead, p.Cycle)
	}
	if p.Wait.N != 6 || p.Wait.Median != 30*time.Minute || p.TimeInStatus[domain.StatusReady].N != 9 {
		t.Errorf("wait %+v, time in ready %+v; want n 6, 30m and n 9", p.Wait, p.TimeInStatus[domain.StatusReady])
	}
}

// periodStore fails the reads only a period makes: the closed tasks, or their status moves.
type periodStore struct {
	*memory.Store
	fail string
}

func (s *periodStore) ListTasks(ctx context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	if s.fail == "closed" && q.Query.Filter.IncludeClosed {
		return nil, errBroken
	}
	return s.Store.ListTasks(ctx, q)
}

func (s *periodStore) StatusMoves(ctx context.Context, q ops.MoveQuery) ([]ops.TaskMoves, error) {
	if s.fail == "moves" && q.Tasks != nil {
		return nil, errBroken
	}
	return s.Store.StatusMoves(ctx, q)
}

// A store failure on a read the period makes is the store's error, and so is a time zone the
// host cannot load (W6-04).
func TestAPeriodReadFailureIsTheStoresError(t *testing.T) {
	for _, fail := range []string{"closed", "moves", "zone"} {
		var s *periodStore
		h := harness.NewCore(t, func(p *ops.Ports) {
			st, _ := p.Tasks.(*memory.Store)
			s = &periodStore{Store: st, fail: fail}
			p.Tasks, p.Events = s, s
		})
		ctx := context.Background()
		if _, err := h.CreateTask(ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
			t.Fatal(err)
		}
		if fail == "zone" {
			if err := h.Store.PutSetting(ctx, "instance.time_zone", []byte(`"Nowhere/Never"`), h.Clock.Now()); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := h.SummarizeFlow(ctx, ownerOnUI, ops.FlowQuery{Days: 7}); err == nil || isRefusal(err) {
			t.Errorf("%s: %v; want the failure, not a refusal", fail, err)
		}
	}
}

func mapKeys(keys []string, names map[string]string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = names[k]
	}
	return out
}

func torontoAt(t *testing.T, s string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Toronto")
	if err == nil {
		var at time.Time
		if at, err = time.ParseInLocation("2006-01-02 15:04", s, loc); err == nil {
			return at
		}
	}
	t.Fatal(err)
	return time.Time{}
}

// e62History is E6.2's made-up history, as W6-02's flow_test.go has it: each task's moves.
var e62History = []struct {
	name  string
	group bool
	moves []string
}{
	{"P", true, []string{"2026-12-01 08:00 ready", "2026-12-03 12:00 done"}},
	{"A", false, []string{"2026-12-01 08:00 ready", "2026-12-01 09:00 claimed", "2026-12-01 09:30 in_progress", "2026-12-01 11:00 in_review", "2026-12-01 12:00 done"}},
	{"B", false, []string{
		"2026-11-30 10:00 inbox", "2026-11-30 12:00 ready", "2026-12-02 09:00 claimed", "2026-12-02 10:00 in_progress", "2026-12-02 16:00 done",
		"2026-12-02 17:00 ready", "2026-12-03 09:00 claimed", "2026-12-03 09:15 in_progress", "2026-12-03 10:15 done",
	}},
	{"C", false, []string{"2026-12-01 10:00 inbox", "2026-12-01 11:00 done"}},
	{"D", false, []string{"2026-12-02 08:00 ready", "2026-12-02 09:00 dropped"}},
	{"E", false, []string{"2026-12-01 13:00 ready", "2026-12-01 14:00 claimed", "2026-12-01 14:10 in_progress"}},
	{"F", false, []string{"2026-12-02 12:00 ready", "2026-12-02 12:30 claimed", "2026-12-02 13:00 in_progress", "2026-12-03 15:00 done", "2026-12-04 09:00 ready"}},
	{"G", false, []string{"2026-12-01 15:00 ready", "2026-12-01 15:30 claimed", "2026-12-01 16:00 in_progress", "2026-12-01 18:00 done", "2026-12-03 08:00 ready", "2026-12-03 08:30 claimed"}},
	{"H", false, []string{"2026-12-03 20:00 ready", "2026-12-03 20:30 claimed", "2026-12-03 21:00 in_progress", "2026-12-03 23:30 done"}},
}

// seedE62 stores E6.2's history as tasks and their status events; it returns each key's name.
func seedE62(t *testing.T, h harness.Core) map[string]string {
	t.Helper()
	ctx, names := context.Background(), map[string]string{}
	for i, x := range e62History {
		in := domain.Input{"title": x.name}
		if x.group {
			in["type"] = "group"
		}
		task, err := domain.NewTask(domain.Filing{ID: uuid.Must(uuid.NewV7()), Number: int64(i + 1), By: domain.OwnerActorID()}, in, domain.WriterProducer, torontoAt(t, x.moves[0][:16]))
		if err != nil {
			t.Fatal(err)
		}
		task.Ordinal = domain.OrdinalAfter("")
		events := e62Moves(t, &task, x.moves)
		if err := h.Store.InsertTask(ctx, task); err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if _, err := h.Store.AppendEvent(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		names[domain.TaskKey("ERG", task.Number)] = x.name
	}
	return names
}

// e62Moves sets the task's fields as its moves leave them and returns its status events.
func e62Moves(t *testing.T, task *domain.Task, moves []string) []domain.Event {
	t.Helper()
	var events []domain.Event
	var from *domain.Status
	for _, m := range moves {
		when, to := torontoAt(t, m[:16]).UTC(), domain.Status(m[17:])
		firsts := map[domain.Status]**time.Time{domain.StatusReady: &task.FirstReadyAt, domain.StatusClaimed: &task.FirstClaimedAt, domain.StatusInProgress: &task.FirstStartedAt}
		if p := firsts[to]; p != nil && *p == nil {
			*p = new(when)
		}
		task.Version++
		events = append(events, domain.Event{
			ID: uuid.Must(uuid.NewV7()), OccurredAt: when, Actor: domain.OwnerActorID(), Surface: domain.SurfaceUI, Action: "task.move",
			Entity: domain.EntityTask, EntityID: task.ID, TaskID: &task.ID, FromStatus: from, ToStatus: new(to), TaskVersion: new(task.Version), Changes: []domain.Change{},
		})
		task.Status, task.StatusChangedAt, task.ClosedAt, from = to, when, nil, new(to)
		if !to.Open() {
			task.ClosedAt = new(when)
		}
	}
	return events
}
