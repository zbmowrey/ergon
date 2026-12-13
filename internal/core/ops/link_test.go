package ops_test

import (
	"context"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// file files n tasks as agent and returns their keys.
func file(t *testing.T, h harness.Core, agent domain.Caller, n int) []string {
	t.Helper()
	keys := make([]string, 0, n)
	for range n {
		task, err := h.CreateTask(context.Background(), agent, ops.TaskInput{Fields: domain.Input{"title": "linked"}})
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, task.Key)
	}
	return keys
}

func link(h harness.Core, agent domain.Caller, from, to, kind string) (ops.LinkAnswer, error) {
	return h.AddLink(context.Background(), agent, ops.LinkAdd{Link: domain.LinkInput{From: from, To: to, Kind: kind}})
}

// LK-2: a depends_on link that would close a loop is refused, naming the loop by keys from the new
// link's from task round to it again; other kinds may point back.
func TestADependsOnLoopIsRefusedAndNamed(t *testing.T) {
	h := harness.NewCore(t)
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	k := file(t, h, agent, 4)
	for _, pair := range [][2]string{{k[0], k[1]}, {k[1], k[2]}, {k[2], k[3]}} {
		if _, err := link(h, agent, pair[0], pair[1], domain.LinkDependsOn); err != nil {
			t.Fatal(err)
		}
	}
	_, err := link(h, agent, k[3], k[1], domain.LinkDependsOn)
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeCycle || !slices.Equal(r.Cycle, []string{k[3], k[1], k[2], k[3]}) {
		t.Fatalf("closing the loop: %v", err)
	}
	if _, err := link(h, agent, k[3], k[0], domain.LinkFollowUpOf); err != nil {
		t.Errorf("a follow_up_of back up the chain: %v", err)
	}
	if _, err := link(h, agent, k[0], k[3], domain.LinkDependsOn); err != nil {
		t.Errorf("a second path down the chain is no loop: %v", err)
	}
}

// LK-1: related_to has no direction, so B related to A is the link A related to B.
func TestRelatedToIsOneLinkEitherWay(t *testing.T) {
	h := harness.NewCore(t)
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	k := file(t, h, agent, 2)
	first, err := link(h, agent, k[1], k[0], domain.LinkRelatedTo)
	if err != nil {
		t.Fatal(err)
	}
	if first.From.Key != k[0] || first.To.Key != k[1] {
		t.Errorf("related_to is kept smaller id first: %s -> %s", first.From.Key, first.To.Key)
	}
	_, err = link(h, agent, k[0], k[1], domain.LinkRelatedTo)
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeDuplicate || r.Existing != first.Link.ID.String() {
		t.Fatalf("the same pair the other way: %v", err)
	}
}

// LK-4: removing a link deletes it; its event keeps what it was, on the from task's history.
func TestRemovingALinkKeepsItInTheHistory(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	k := file(t, h, agent, 2)
	added, err := link(h, agent, k[0], k[1], domain.LinkSupersedes)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := h.RemoveLink(ctx, agent, ops.LinkRemove{Link: added.Link.ID.String(), Reason: new("wrong way round")})
	if err != nil || gone.Link != added.Link || gone.From.Version != added.From.Version {
		t.Fatalf("remove: %+v %v", gone, err)
	}
	if _, err = h.RemoveLink(ctx, agent, ops.LinkRemove{Link: added.Link.ID.String()}); !isCode(err, domain.CodeNotFound) {
		t.Errorf("removing it again: %v", err)
	}
	if _, err = h.RemoveLink(ctx, agent, ops.LinkRemove{Link: "ERG-1"}); !isCode(err, domain.CodeNotFound) {
		t.Errorf("a link named by no id: %v", err)
	}
	history, err := h.TaskHistory(ctx, agent, k[0], ops.Page{Limit: ops.PageMax})
	if err != nil || len(history.Events) != 3 {
		t.Fatalf("history: %+v %v", history, err)
	}
	e := history.Events[2]
	if e.Action != ops.OpLinkRemove || e.Entity != domain.EntityLink || *e.Reason != "wrong way round" || string(e.Changes[2].Before) != `"supersedes"` {
		t.Errorf("the removal's event: %+v", e)
	}
}

// P-14 criterion 1 in the core: task.get's include=links shows the link on both tasks, each with
// both ends, so the to task reads it as the inverse.
func TestALinkIsIncludedOnBothTasks(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	k := file(t, h, agent, 2)
	if _, err := link(h, agent, k[0], k[1], domain.LinkDependsOn); err != nil {
		t.Fatal(err)
	}
	for _, key := range k {
		got, err := h.GetTaskWith(ctx, agent, key, []string{ops.IncludeLinks})
		if err != nil || len(got.Links) != 1 || got.Links[0].From.Key != k[0] || got.Links[0].To.Key != k[1] {
			t.Errorf("%s: %+v %v", key, got.Links, err)
		}
	}
}
