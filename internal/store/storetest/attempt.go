package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// laneOpus is the lane most of the attempt cases claim in.
const (
	laneOpus   = "opus"
	laneSonnet = "sonnet"
)

var attemptCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"AnAttemptRoundTripsAndItsLifeIsWritten", attemptRoundTrip},
	{"ATaskHasAtMostOneOpenAttempt", attemptOneOpen},
	{"AClaimTakesTheFirstEligibleTaskInOrder", claimOrder},
	{"EveryEligibleTaskIsReadWhenAskedFor", eligiblePastAPage},
	{"AClaimCanAskForTheApproval", claimApproved},
}

func newAttempt(task domain.Task, number int64, lane string) domain.Attempt {
	owner := domain.OwnerActorID()
	return domain.Attempt{
		ID: uuid.Must(uuid.NewV7()), TaskID: task.ID, Number: number, State: domain.AttemptClaimed, ClaimedBy: owner, Holder: owner,
		Lane: lane, TaskLane: lane, TaskVersionAtClaim: 1, ContractSnapshot: json.RawMessage(`{"goal": "g"}`), ClaimedAt: at,
		LeaseExpiresAt: new(at.Add(30 * time.Minute)),
	}
}

func insertAttempts(t *testing.T, s Subject, tasks []domain.Task, attempts ...domain.Attempt) error {
	t.Helper()
	return unit(t, s, func(ctx context.Context) error {
		for _, tk := range tasks {
			if err := s.Tasks.InsertTask(ctx, tk); err != nil {
				return err
			}
		}
		for _, a := range attempts {
			if err := s.Attempts.InsertAttempt(ctx, a); err != nil {
				return err
			}
		}
		return nil
	})
}

func attemptRoundTrip(t *testing.T, s Subject) {
	ctx := context.Background()
	one, two := newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{})
	first := newAttempt(one, 1, laneOpus)
	first.WorkerLabel, first.SessionRef, first.AgentKind, first.Model = new("alpha"), new("s-1"), new("claude-code"), new("opus-5")
	first.Result = domain.Result{ // a result before its finish only proves the columns round-trip (W4-04)
		Summary: new("done"), Changed: []domain.ChangedFile{{Repo: new("ergon"), Path: "a.go", Note: new("n")}, {Path: "b.go"}},
		Commits: []domain.CommitRef{}, Findings: []string{"one"}, Verified: new("ok"), Next: new("next"), ResultRaw: new("STATUS: done"),
	}
	first.Usage = domain.Usage{ // C-19: a figure not known stays null, never 0
		InputTokens: new(int64(1200)), Turns: new(int64(0)), CostUSD: new("0.412"), Detail: json.RawMessage(`{"model": "opus"}`),
	}
	second := newAttempt(two, 1, laneSonnet)
	second.ClaimedAt, second.LeaseExpiresAt = at.Add(time.Second), new(at.Add(time.Minute))
	if err := insertAttempts(t, s, []domain.Task{one, two}, first, second); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if got, err := s.Attempts.Attempt(ctx, first.ID); err != nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("Attempt:\n got %+v %v\nwant %+v", got, err, first)
	}
	if _, err := s.Attempts.Attempt(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("an unknown attempt: %v", err)
	}
	if got, _ := s.Attempts.ExpiredAttempts(ctx, at.Add(time.Minute), 10); len(got) != 1 || got[0].ID != second.ID {
		t.Errorf("ExpiredAttempts at +1m: %+v", got)
	}
	if got, _ := s.Attempts.OpenAttempts(ctx, nil); len(got) != 2 || got[0].ID != first.ID {
		t.Errorf("OpenAttempts: %+v", got)
	}
	if got, _ := s.Attempts.OpenAttempts(ctx, []string{laneSonnet}); len(got) != 1 || got[0].ID != second.ID {
		t.Errorf("OpenAttempts of sonnet: %+v", got)
	}
	attemptFilters(t, s, one, first, second)
	attemptLife(t, s, one, first)
}

// attemptFilters is ListAttempts: each filter any of its values, nil for none, oldest claim first.
func attemptFilters(t *testing.T, s Subject, one domain.Task, first, second domain.Attempt) {
	t.Helper()
	ctx := context.Background()
	other := uuid.Must(uuid.NewV7())
	for _, c := range []struct {
		name string
		q    ops.AttemptQuery
		want []uuid.UUID
	}{
		{"none", ops.AttemptQuery{}, []uuid.UUID{first.ID, second.ID}},
		{"a task", ops.AttemptQuery{Tasks: []uuid.UUID{one.ID}}, []uuid.UUID{first.ID}},
		{"a lane", ops.AttemptQuery{Lanes: []string{laneSonnet, "nothing"}}, []uuid.UUID{second.ID}},
		{"a state", ops.AttemptQuery{States: []string{"claimed"}}, []uuid.UUID{first.ID, second.ID}},
		{"no such state", ops.AttemptQuery{States: []string{"ended"}}, nil},
		{"an outcome", ops.AttemptQuery{Outcomes: []string{"done"}}, nil},
		{"the holder", ops.AttemptQuery{Holders: []uuid.UUID{domain.OwnerActorID()}, ClaimedBy: []uuid.UUID{domain.OwnerActorID()}}, []uuid.UUID{first.ID, second.ID}},
		{"another holder", ops.AttemptQuery{Holders: []uuid.UUID{other}}, nil},
	} {
		got, err := s.Attempts.ListAttempts(ctx, c.q)
		var ids []uuid.UUID
		for _, a := range got {
			ids = append(ids, a.ID)
		}
		if err != nil || !slices.Equal(ids, c.want) {
			t.Errorf("ListAttempts by %s: %v (error %v), want %v", c.name, ids, err, c.want)
		}
	}
}

// attemptLife writes an attempt's whole life over it and reads it back.
func attemptLife(t *testing.T, s Subject, one domain.Task, first domain.Attempt) {
	t.Helper()
	ctx := context.Background()
	lived := first
	lived.State, lived.StartedAt, lived.ProgressNote, lived.ProgressAt = domain.AttemptRunning, new(at), new("half"), new(at)
	lived.NudgeCount, lived.LastNudgeAt, lived.NotifiedSeq, lived.StaleCallAt, lived.StaleCallCount = 1, new(at), 7, new(at), 2
	lived.Renew(at.Add(time.Minute), time.Hour)
	lived.End(domain.OutcomeReleased, domain.OwnerActorID(), new("no worker"), at.Add(2*time.Minute))
	if err := unit(t, s, func(ctx context.Context) error { return s.Attempts.UpdateAttempt(ctx, lived) }); err != nil {
		t.Fatalf("UpdateAttempt: %v", err)
	}
	if got, _ := s.Attempts.Attempt(ctx, first.ID); !reflect.DeepEqual(got, lived) {
		t.Errorf("after the update:\n got %+v\nwant %+v", got, lived)
	}
	if got, _ := s.Attempts.OpenAttempts(ctx, nil); len(got) != 1 {
		t.Errorf("an ended attempt is not open: %+v", got)
	}
	if got, _ := s.Attempts.TaskAttempts(ctx, one.ID); len(got) != 1 || got[0].ID != first.ID {
		t.Errorf("TaskAttempts: %+v", got)
	}
}

func attemptOneOpen(t *testing.T, s Subject) {
	task := newTask(t, 1, domain.Input{})
	first := newAttempt(task, 1, laneOpus)
	if err := insertAttempts(t, s, []domain.Task{task}, first); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := insertAttempts(t, s, nil, newAttempt(task, 2, laneOpus)); err == nil {
		t.Fatal("a second open attempt of one task was kept (I-3)")
	}
	first.End(domain.OutcomeExpired, domain.OwnerActorID(), nil, at)
	if err := unit(t, s, func(ctx context.Context) error { return s.Attempts.UpdateAttempt(ctx, first) }); err != nil {
		t.Fatalf("end: %v", err)
	}
	if err := insertAttempts(t, s, nil, newAttempt(task, 2, laneOpus)); err != nil {
		t.Errorf("a new attempt once the first ended: %v", err)
	}
}

// eligiblePastAPage: more eligible tasks than a page holds are all read when the core asks for that
// many, as queue.peek does to find the oldest ready one.
func eligiblePastAPage(t *testing.T, s Subject) {
	tasks := make([]domain.Task, domain.PageMax+1)
	for i := range tasks {
		tasks[i] = newTask(t, int64(i+1), domain.Input{})
		tasks[i].Status, tasks[i].Lane = domain.StatusReady, new(laneOpus)
	}
	if err := insertAttempts(t, s, tasks); err != nil {
		t.Fatalf("insert: %v", err)
	}
	q := ops.ClaimQuery{Lanes: []string{laneOpus}, AnyKind: true, Now: at}
	ids, count, err := s.Queue.EligibleTasks(context.Background(), q, len(tasks))
	if err != nil || count != len(tasks) || len(ids) != len(tasks) {
		t.Errorf("EligibleTasks: %d ids of %d, %v; want all %d", len(ids), count, err, len(tasks))
	}
}

// claimOrder files ten ready tasks of which four are eligible for opus, and reads the pull order.
func claimOrder(t *testing.T, s Subject) {
	ctx := context.Background()
	n := int64(0)
	ready := func(lane string, p domain.Priority, change func(*domain.Task)) domain.Task {
		n++
		tk := newTask(t, n, domain.Input{})
		tk.Status, tk.Lane, tk.Priority, tk.Ordinal = domain.StatusReady, &lane, p, domain.OrdinalAfter("")
		if change != nil {
			change(&tk)
		}
		return tk
	}
	normal, urgent, anyLane := ready(laneOpus, domain.PriorityNormal, nil), ready(laneOpus, domain.PriorityUrgent, nil), ready("any", domain.PriorityHigh, nil)
	parent := ready(laneOpus, domain.PriorityUrgent, nil)
	waits := ready(laneOpus, domain.PriorityUrgent, nil)
	tasks := []domain.Task{
		normal, urgent, anyLane, parent, waits,
		ready(laneOpus, domain.PriorityUrgent, func(tk *domain.Task) { tk.Status = domain.StatusInbox }),
		ready(laneOpus, domain.PriorityUrgent, func(tk *domain.Task) { tk.Type = domain.TypeGroup }),
		ready(laneOpus, domain.PriorityUrgent, func(tk *domain.Task) { tk.NotBefore = new(at.Add(time.Hour)) }),
		ready(laneOpus, domain.PriorityUrgent, func(tk *domain.Task) { tk.AgentKind = new("codex") }),
		ready("sonnet", domain.PriorityUrgent, nil),
		ready(laneOpus, domain.PriorityLow, func(tk *domain.Task) { tk.ParentID = &parent.ID; tk.Status = domain.StatusInbox }),
	}
	if err := insertAttempts(t, s, tasks); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := unit(t, s, func(ctx context.Context) error {
		return s.Links.InsertLink(ctx, domain.Link{
			ID: uuid.Must(uuid.NewV7()), From: waits.ID, To: normal.ID, Kind: domain.LinkDependsOn, CreatedBy: domain.OwnerActorID(), CreatedAt: at,
		})
	}); err != nil {
		t.Fatalf("InsertLink: %v", err)
	}
	q := ops.ClaimQuery{Lanes: []string{laneOpus, "any"}, AgentKind: new("claude-code"), Now: at}
	ids, count, err := s.Queue.EligibleTasks(ctx, q, 10)
	if want := []uuid.UUID{urgent.ID, anyLane.ID, normal.ID}; err != nil || count != 3 || !slices.Equal(ids, want) {
		t.Errorf("EligibleTasks: %v (%d) %v, want %v", ids, count, err, want)
	}
	q.AnyKind = true
	if _, count, _ := s.Queue.EligibleTasks(ctx, q, 1); count != 4 {
		t.Errorf("EligibleTasks of any kind counts %d, want 4", count)
	}
	q.AnyKind = false
	var got uuid.UUID
	if err := unit(t, s, func(ctx context.Context) error {
		var err error
		got, err = s.Queue.ClaimNext(ctx, q)
		return err
	}); err != nil || got != urgent.ID {
		t.Errorf("ClaimNext: %v %v, want the urgent task", got, err)
	}
	q.Lanes = []string{"fable"}
	if err := unit(t, s, func(ctx context.Context) error { _, err := s.Queue.ClaimNext(ctx, q); return err }); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("ClaimNext of an empty lane: %v", err)
	}
}

// claimApproved: a query that asks for approved tasks passes over one that needs an approval and has
// none (02#11.1, PK-5); any other query does not look.
func claimApproved(t *testing.T, s Subject) {
	ctx := context.Background()
	of := func(n int64, needs bool, approved *time.Time) domain.Task {
		tk := newTask(t, n, domain.Input{})
		tk.Status, tk.Lane, tk.RequiresApproval, tk.ApprovedAt = domain.StatusReady, new(laneOpus), needs, approved
		if approved != nil {
			tk.ApprovedBy = new(domain.OwnerActorID())
		}
		return tk
	}
	pending, plain, approved := of(1, true, nil), of(2, false, nil), of(3, true, &at)
	if err := insertAttempts(t, s, []domain.Task{pending, plain, approved}); err != nil {
		t.Fatalf("insert: %v", err)
	}
	q := ops.ClaimQuery{Lanes: []string{laneOpus}, AnyKind: true, Now: at}
	if _, count, err := s.Queue.EligibleTasks(ctx, q, 10); err != nil || count != 3 {
		t.Errorf("without the filter: %d, %v; want 3", count, err)
	}
	q.Approved = true
	ids, count, err := s.Queue.EligibleTasks(ctx, q, 10)
	if want := []uuid.UUID{plain.ID, approved.ID}; err != nil || count != 2 || !slices.Equal(ids, want) {
		t.Errorf("approved only: %v (%d), %v; want %v", ids, count, err, want)
	}
	if err := unit(t, s, func(ctx context.Context) error {
		got, err := s.Queue.ClaimNext(ctx, q)
		if got != plain.ID {
			t.Errorf("ClaimNext: %v, want the first with no approval missing", got)
		}
		return err
	}); err != nil {
		t.Error(err)
	}
}
