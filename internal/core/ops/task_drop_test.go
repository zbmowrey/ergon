package ops_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// brokenDrop adds to brokenLinks the store methods only task.drop calls.
type brokenDrop struct{ brokenLinks }

func (b brokenDrop) InsertLink(ctx context.Context, l domain.Link) error {
	return errors.Join(b.err("InsertLink"), b.Store.InsertLink(ctx, l))
}

func (b brokenDrop) UpdateTask(ctx context.Context, t domain.Task) error {
	return errors.Join(b.err("UpdateTask"), b.Store.UpdateTask(ctx, t))
}

// dropping files two tasks on a core whose store method *fail names fails once it is set.
func dropping(t *testing.T, fail *string) (harness.Core, domain.Caller, []string) {
	t.Helper()
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		b := brokenDrop{brokenLinks{Store: store, fail: fail}}
		p.Links, p.Tasks = b, b
	})
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	return h, agent, file(t, h, agent, 2)
}

func drop(h harness.Core, c domain.Caller, task string, r domain.Resolution, other string) (domain.Task, error) {
	in := ops.TaskDrop{Task: task, Drop: domain.DropInput{Resolution: r}, Reason: new("not needed")}
	if other != "" {
		in.Drop.OtherTask = &other
	}
	got, err := h.DropTask(context.Background(), c, in)
	return got.Task, err
}

// A drop as superseded links the other task to the dropped one and writes the task's event, then
// the link's; a link that is there already is kept, with no event; a dropped task is not dropped again.
func TestDropLinksTheOtherTaskOnce(t *testing.T) {
	fail := ""
	h, agent, k := dropping(t, &fail)
	ctx := context.Background()
	if _, err := link(h, agent, k[1], k[0], domain.LinkSupersedes); err != nil {
		t.Fatal(err)
	}
	got, err := drop(h, agent, k[0], domain.ResolutionSuperseded, k[1])
	if err != nil || got.LastEventSeq != 4 {
		t.Fatalf("task.drop: %+v %v; want the task's event alone, the link being there", got, err)
	}
	h2, agent, k := dropping(t, &fail)
	got, err = drop(h2, agent, k[0], domain.ResolutionDuplicate, k[1])
	events, _ := h2.Store.Events(ctx, ops.EventQuery{After: 2, Through: 4, Limit: 5})
	if err != nil || len(events) != 2 || events[0].Entity != domain.EntityTask || events[1].Entity != domain.EntityLink || *events[1].TaskID != got.ID {
		t.Errorf("task.drop: %v; events %+v, want the task's, then the link's on the dropped task", err, events)
	}
	if _, err := drop(h2, agent, k[0], domain.ResolutionWontDo, ""); codeOf(err) != domain.CodeInvalidTransition {
		t.Errorf("dropping a dropped task: %v", err)
	}
}

// PC-4: a parent with an open child is not dropped, and the refusal names the child. The other task
// must be another task, and there.
func TestDropRefusals(t *testing.T) {
	fail := ""
	h, agent, k := dropping(t, &fail)
	parent, _ := h.GetTask(context.Background(), agent, k[0])
	if _, err := h.CreateTask(context.Background(), agent, ops.TaskInput{Fields: domain.Input{"title": "child", "parent_id": parent.ID}}); err != nil {
		t.Fatal(err)
	}
	_, err := drop(h, agent, k[0], domain.ResolutionObsolete, "")
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeOpenChildren || !strings.HasSuffix(r.Detail, "ERG-3") {
		t.Errorf("task.drop of a parent: %v", err)
	}
	for other, code := range map[string]domain.Code{k[1]: domain.CodeValidationFailed, "ERG-404": domain.CodeNotFound} {
		if _, err = drop(h, agent, k[1], domain.ResolutionDuplicate, other); codeOf(err) != code {
			t.Errorf("duplicate of %s: %v; want %s", other, err, code)
		}
	}
}

// A store failure inside task.drop is its error, not a refusal (PL-5), and writes no event.
func TestATaskDropStoreFailureLeavesNothing(t *testing.T) {
	for _, method := range []string{"TaskForUpdate", "LockGraph", "FindLink", "InsertLink", "UpdateTask"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h, agent, k := dropping(t, &fail)
			before, _ := h.Store.HighWaterSeq(context.Background())
			fail = method
			if _, err := drop(h, agent, k[0], domain.ResolutionDuplicate, k[1]); !errors.Is(err, errBroken) {
				t.Errorf("task.drop: %v; want the store's failure", err)
			}
			if after, _ := h.Store.HighWaterSeq(context.Background()); after != before {
				t.Errorf("%d events written", after-before)
			}
		})
	}
}
