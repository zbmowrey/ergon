package ops_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

func cascade(h harness.Core, c domain.Caller, task string, change ...func(*ops.TaskDrop)) (ops.Dropped, error) {
	in := ops.TaskDrop{Task: task, Drop: domain.DropInput{Resolution: domain.ResolutionObsolete}, Reason: new("not needed"), Cascade: true}
	for _, f := range change {
		f(&in)
	}
	return h.DropTask(context.Background(), c, in)
}

func keysOf(tasks []*domain.Task) string {
	keys := make([]string, 0, len(tasks))
	for _, t := range tasks {
		keys = append(keys, t.Key)
	}
	return strings.Join(keys, " ")
}

// family files ERG-1 with the children ERG-2 and ERG-3, and ERG-4 below ERG-2.
func family(t *testing.T, h harness.Core, c domain.Caller) []domain.Task {
	t.Helper()
	var out []domain.Task
	for _, parent := range []int{-1, 0, 0, 1} {
		fields := domain.Input{"title": "one of the family", "goal": "g", "lane": domain.LaneAny}
		if parent >= 0 {
			fields["parent_id"] = out[parent].ID
		}
		out = append(out, filed(t, h, c, fields))
	}
	return out
}

// holdsCascaded: ERG-4, ERG-2 and ERG-3 went in that order, ERG-3's question after it.
func holdsCascaded(t *testing.T, what string, got []*domain.Task, before int64) {
	t.Helper()
	if keysOf(got) != "ERG-4 ERG-2 ERG-3" {
		t.Fatalf("%s dropped %s", what, keysOf(got))
	}
	for i, k := range got {
		if k.Status != domain.StatusDropped || *k.Resolution != domain.ResolutionObsolete || *k.StatusNote != "not needed" || k.LastEventSeq != before+[]int64{1, 2, 4}[i] {
			t.Errorf("%s: %s is %s, last event %d", what, k.Key, k.Status, k.LastEventSeq)
		}
	}
}

// PC-4 with cascade: the whole open tree goes, deepest first, one event each under one request and
// a question's withdrawal after its task's; a closed child is left as it is. A retry with the same
// key gives the same answer and writes nothing.
func TestCascadeDropsTheOpenTreeDeepestFirst(t *testing.T) {
	fail, ctx := "", context.Background()
	h, agent := closing(t, &fail)
	tasks := family(t, h, agent)
	closed := filed(t, h, agent, domain.Input{"title": "closed", "parent_id": tasks[0].ID})
	if _, err := closeTask(h, agent, closed.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := h.AskQuestion(ctx, agent, ops.QuestionAsk{Task: tasks[2].Key, Question: domain.QuestionInput{Body: new("Which way?"), Blocking: new(true)}}); err != nil {
		t.Fatal(err)
	}
	before, _ := h.Store.HighWaterSeq(ctx)
	agent.IdempotencyKey, agent.RequestID = "cascade-1", "one call"
	for _, attempt := range []string{"the call", "its retry"} {
		got, err := cascade(h, agent, tasks[0].Key)
		if err != nil || got.Status != domain.StatusDropped || got.Key != "ERG-1" || got.LastEventSeq != before+5 {
			t.Fatalf("%s: %+v, %v", attempt, got.Task, err)
		}
		holdsCascaded(t, attempt, got.Cascaded, before)
	}
	holdsCascadeEvents(t, h, before, tasks)
	if left, err := h.GetTask(ctx, agent, closed.Key); err != nil || left.Status != domain.StatusDone {
		t.Errorf("the closed child: %+v %v", left.Status, err)
	}
}

// holdsCascadeEvents: one event for each task and the question, all of the one call.
func holdsCascadeEvents(t *testing.T, h harness.Core, before int64, tasks []domain.Task) {
	t.Helper()
	events, _ := h.Store.Events(context.Background(), ops.EventQuery{After: before, Through: before + 100, Limit: 20})
	about := make([]uuid.UUID, 0, len(events))
	for _, e := range events {
		about = append(about, *e.TaskID)
		if e.Action != ops.OpTaskDrop || e.RequestID == nil || *e.RequestID != "one call" || e.Reason == nil || *e.Reason != "not needed" {
			t.Errorf("event %+v", e)
		}
	}
	if !slices.Equal(about, []uuid.UUID{tasks[3].ID, tasks[1].ID, tasks[2].ID, tasks[2].ID, tasks[0].ID}) || events[3].Entity != domain.EntityQuestion {
		t.Errorf("events are about %v", about)
	}
}

// ERG-2372: a held task below refuses the whole call, naming it, with force or without and even to
// its holder; force still takes the task the call names.
func TestCascadeTakesNoHeldChild(t *testing.T) {
	fail, ctx := "", context.Background()
	h, agent := closing(t, &fail)
	tasks := family(t, h, agent)
	_, err := h.ReadyTask(ctx, agent, ops.TaskReady{Task: tasks[3].Key})
	if err == nil {
		_, err = h.ClaimTask(ctx, agent, ops.QueueClaim{Task: &tasks[3].Key})
	}
	if err != nil {
		t.Fatal(err)
	}
	before, _ := h.Store.HighWaterSeq(ctx)
	for _, c := range []domain.Caller{agent, ownerOnUI} {
		for _, force := range []bool{false, true} {
			_, err := cascade(h, c, tasks[0].Key, func(in *ops.TaskDrop) { in.Force = force })
			if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeTaskHeld || !strings.HasSuffix(r.Detail, ": ERG-4") {
				t.Errorf("force %v: %v; want task_held naming ERG-4", force, err)
			}
		}
	}
	if after, _ := h.Store.HighWaterSeq(ctx); after != before {
		t.Errorf("the refusals wrote %d events", after-before)
	}
	if kid, err := h.GetTask(ctx, agent, tasks[2].Key); err != nil || kid.Status != domain.StatusInbox {
		t.Errorf("the free child is %s, %v; want it left in the inbox", kid.Status, err)
	}
	if got, err := cascade(h, ownerOnUI, tasks[3].Key, func(in *ops.TaskDrop) { in.Force = true }); err != nil || got.CurrentAttemptID != nil || len(got.Cascaded) != 0 {
		t.Errorf("force on the named task: %+v %v", got, err)
	}
}

// A cascade refuses a closed task as a drop does, and another task that it would drop too.
func TestCascadeRefusals(t *testing.T) {
	fail := ""
	h, agent := closing(t, &fail)
	tasks := family(t, h, agent)
	_, err := cascade(h, agent, tasks[0].Key, func(in *ops.TaskDrop) {
		in.Drop = domain.DropInput{Resolution: domain.ResolutionSuperseded, OtherTask: &tasks[3].Key}
	})
	if r, ok := domain.RefusalOf(err); !ok || len(r.Fields) != 1 || r.Fields[0].Field != "other_task" {
		t.Errorf("superseded by a task below: %v", err)
	}
	if _, err = cascade(h, agent, tasks[0].Key); err != nil {
		t.Fatal(err)
	}
	for task, code := range map[string]domain.Code{tasks[0].Key: domain.CodeInvalidTransition, "ERG-404": domain.CodeNotFound} {
		if _, err = cascade(h, agent, task); codeOf(err) != code {
			t.Errorf("%s: %v; want %s", task, err, code)
		}
	}
}

// lateChild files one more child when the first row lock is taken, as another call could between
// the cascade's read and its locks; it records the order of the locks.
type lateChild struct {
	*memory.Store
	child  *domain.Task
	locked *[]uuid.UUID
}

func (s lateChild) TaskForUpdate(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	*s.locked = append(*s.locked, id)
	if late := *s.child; late.Number != 0 {
		s.child.Number = 0
		if err := s.InsertTask(ctx, late); err != nil {
			return domain.Task{}, err
		}
	}
	return s.Store.TaskForUpdate(ctx, id)
}

func TestCascadeLocksInIDOrderAndTakesAChildFiledMeanwhile(t *testing.T) {
	var child domain.Task
	var locked []uuid.UUID
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Tasks = lateChild{Store: store, child: &child, locked: &locked}
	})
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	tasks := family(t, h, agent)
	child, locked = tasks[2], nil
	child.ID, child.Number = uuid.Must(uuid.NewV7()), 5
	got, err := cascade(h, agent, tasks[0].Key)
	if err != nil || keysOf(got.Cascaded) != "ERG-4 ERG-2 ERG-3 ERG-5" {
		t.Fatalf("dropped %s, %v; want the late child too", keysOf(got.Cascaded), err)
	}
	if len(locked) < 5 || !slices.IsSortedFunc(locked[:4], func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }) {
		t.Errorf("locked %v; want the tree in id order", locked)
	}
}

// A store failure inside a cascade is its error, not a refusal (PL-5), and writes no event.
func TestCascadeStoreFailures(t *testing.T) {
	for _, method := range []string{"TaskForUpdate", "ListTasks", "UpdateTask"} {
		fail := ""
		h, agent := closing(t, &fail)
		tasks := family(t, h, agent)
		before, _ := h.Store.HighWaterSeq(context.Background())
		fail = method
		if _, err := cascade(h, agent, tasks[0].Key); !errors.Is(err, errBroken) {
			t.Errorf("%s: %v; want the store's failure", method, err)
		}
		if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
			t.Errorf("%s: %d events written", method, after-before)
		}
	}
}
