package ops_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/store/memory"
)

// brokenLinks is the memory store with the method *fail names failing, once it is set.
type brokenLinks struct {
	*memory.Store
	fail *string
}

func (b brokenLinks) err(name string) error {
	if *b.fail == name {
		return errBroken
	}
	return nil
}

func (b brokenLinks) LockGraph(ctx context.Context) error {
	return errors.Join(b.err("LockGraph"), b.Store.LockGraph(ctx))
}

func (b brokenLinks) FindLink(ctx context.Context, from, to uuid.UUID, kind string) (domain.Link, error) {
	if err := b.err("FindLink"); err != nil {
		return domain.Link{}, err
	}
	return b.Store.FindLink(ctx, from, to, kind)
}

func (b brokenLinks) DependsOn(ctx context.Context, task uuid.UUID) ([]domain.Link, error) {
	if err := b.err("DependsOn"); err != nil {
		return nil, err
	}
	return b.Store.DependsOn(ctx, task)
}

func (b brokenLinks) DeleteLink(ctx context.Context, id uuid.UUID) error {
	if err := b.err("DeleteLink"); err != nil {
		return err
	}
	return b.Store.DeleteLink(ctx, id)
}

func (b brokenLinks) TaskLinks(ctx context.Context, task uuid.UUID) ([]domain.Link, error) {
	if err := b.err("TaskLinks"); err != nil {
		return nil, err
	}
	return b.Store.TaskLinks(ctx, task)
}

func (b brokenLinks) TaskForUpdate(ctx context.Context, id uuid.UUID) (domain.Task, error) {
	if err := b.err("TaskForUpdate"); err != nil {
		return domain.Task{}, err
	}
	return b.Store.TaskForUpdate(ctx, id)
}

// A store failure inside link.add is its error, not a refusal (PL-5), and writes no event; with
// none, the link that closes ERG-2 -> ERG-1 -> ERG-2 is refused naming that loop (LK-2).
func TestALinkAddStoreFailureLeavesNothing(t *testing.T) {
	for _, method := range []string{"", "LockGraph", "FindLink", "DependsOn", "TaskForUpdate"} {
		t.Run(method, func(t *testing.T) { linkWithFailing(t, method) })
	}
}

// linkWithFailing files ERG-1 and ERG-2, makes ERG-2 depend on ERG-1, then links ERG-1 to ERG-2
// with method failing.
func linkWithFailing(t *testing.T, method string) {
	fail := ""
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		b := brokenLinks{Store: store, fail: &fail}
		p.Links, p.Tasks = b, b
	})
	ctx, agent := context.Background(), domain.Caller{ActorID: harness.Agent(0).ID}
	for range 2 {
		if _, err := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "linked"}}); err != nil {
			t.Fatal(err)
		}
	}
	in := ops.LinkAdd{Link: domain.LinkInput{From: "ERG-2", To: "ERG-1", Kind: domain.LinkDependsOn}}
	if _, err := h.AddLink(ctx, agent, in); err != nil {
		t.Fatal(err)
	}
	before, _ := h.Store.HighWaterSeq(ctx)
	fail, in.Link.From, in.Link.To = method, "ERG-1", "ERG-2"
	if method == "TaskForUpdate" { // a link that passes its checks
		in.Link.Kind = domain.LinkSupersedes
	}
	_, err := h.AddLink(ctx, agent, in)
	if r, ok := domain.RefusalOf(err); method == "" && (!ok || !slices.Equal(r.Cycle, []string{"ERG-1", "ERG-2", "ERG-1"})) {
		t.Errorf("the loop: %v", err)
	} else if method != "" && !errors.Is(err, errBroken) {
		t.Errorf("link.add: %v; want the store's failure", err)
	}
	if after, _ := h.Store.HighWaterSeq(ctx); after != before {
		t.Errorf("%d events written", after-before)
	}
}

// A store failure inside link.remove is its error and leaves the link where it was.
func TestALinkRemoveStoreFailureLeavesTheLink(t *testing.T) {
	for _, method := range []string{"DeleteLink", "TaskForUpdate"} {
		t.Run(method, func(t *testing.T) {
			fail := ""
			h := harness.NewCore(t, func(p *ops.Ports) {
				store, _ := p.Tasks.(*memory.Store)
				b := brokenLinks{Store: store, fail: &fail}
				p.Links, p.Tasks = b, b
			})
			ctx, agent := context.Background(), domain.Caller{ActorID: harness.Agent(0).ID}
			k := file(t, h, agent, 2)
			added, err := link(h, agent, k[0], k[1], domain.LinkRelatedTo)
			if err != nil {
				t.Fatal(err)
			}
			fail = method
			if _, err = h.RemoveLink(ctx, agent, ops.LinkRemove{Link: added.Link.ID.String()}); !errors.Is(err, errBroken) {
				t.Errorf("link.remove: %v; want the store's failure", err)
			}
			if _, err = h.Store.Link(ctx, added.Link.ID); err != nil {
				t.Errorf("the link is gone: %v", err)
			}
		})
	}
}

// A store failure reading a task's links is task.get's error (PL-5).
func TestIncludeLinksStoreFailure(t *testing.T) {
	fail := ""
	h := harness.NewCore(t, func(p *ops.Ports) {
		store, _ := p.Tasks.(*memory.Store)
		p.Links = brokenLinks{Store: store, fail: &fail}
	})
	ctx, agent := context.Background(), domain.Caller{ActorID: harness.Agent(0).ID}
	k := file(t, h, agent, 1)
	fail = "TaskLinks"
	if _, err := h.GetTaskWith(ctx, agent, k[0], []string{ops.IncludeLinks}); !errors.Is(err, errBroken) {
		t.Errorf("task.get include=links: %v; want the store's failure", err)
	}
}
