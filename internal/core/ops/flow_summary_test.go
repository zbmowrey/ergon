package ops_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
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
		"deleted without admin":    {r.one, ops.FlowQuery{Filter: domain.TaskFilter{Deleted: domain.DeletedInclude}}, domain.CodeForbidden},
		"an actor nobody knows of": {domain.Caller{ActorID: uuid.Nil, Surface: domain.SurfaceUI}, ops.FlowQuery{}, domain.CodeForbidden},
	} {
		_, err := r.h.SummarizeFlow(r.ctx, c.caller, c.in)
		wantCode(t, name, err, c.code)
	}
}
