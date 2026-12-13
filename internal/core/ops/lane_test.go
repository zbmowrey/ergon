package ops_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestLaneWritesRefuseAndSkipNoChange holds what lane.save and lane.archive refuse, and that a
// call changing nothing writes no event (E-2).
func TestLaneWritesRefuseAndSkipNoChange(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	save := func(key string, guarded bool, accepts ...string) error {
		_, err := h.SaveLane(ctx, ownerCaller, ops.LaneSaveInput{Lane: domain.LaneSave{Key: key, Name: key, Guarded: guarded, AcceptsFrom: accepts}})
		return err
	}
	archive := func(key string) error {
		_, err := h.ArchiveLane(ctx, ownerCaller, ops.LaneArchiveInput{Key: key})
		return err
	}
	for i, got := range []error{save("fable", true), save("fable", true), archive("fable"), archive("fable")} {
		if got != nil {
			t.Errorf("step %d: %v", i, got)
		}
	}
	for i, c := range []struct {
		err  error
		code domain.Code
	}{
		{save("opus", false, "fable"), domain.CodeValidationFailed},
		{archive("nowhere"), domain.CodeNotFound},
		{archive(domain.LaneAny), domain.CodeValidationFailed},
	} {
		if !isCode(c.err, c.code) {
			t.Errorf("refusal %d: want %s, got %v", i, c.code, c.err)
		}
	}
	if high, _ := h.Store.HighWaterSeq(ctx); high != 2 {
		t.Errorf("%d events; want one save and one archive", high)
	}
}

// brokenLanes is the lanes store with one method failing.
type brokenLanes struct {
	ops.LaneStore
	fail string
}

func (b brokenLanes) LockLanes(ctx context.Context) error {
	return errors.Join(b.failed("lock"), b.LaneStore.LockLanes(ctx))
}

func (b brokenLanes) Lanes(ctx context.Context) ([]domain.Lane, error) {
	lanes, err := b.LaneStore.Lanes(ctx)
	return lanes, errors.Join(b.failed("read"), err)
}

func (b brokenLanes) PutLane(ctx context.Context, l domain.Lane) error {
	return errors.Join(b.failed("put"), b.LaneStore.PutLane(ctx, l))
}

func (b brokenLanes) failed(name string) error {
	if b.fail == name {
		return errBroken
	}
	return nil
}

func TestALaneStoreFailureIsTheWritesError(t *testing.T) {
	for _, fail := range []string{"lock", "read", "put"} {
		h := harness.NewCore(t, func(p *ops.Ports) { p.Lanes = brokenLanes{p.Lanes, fail} })
		ctx := context.Background()
		if err := h.Store.PutLane(ctx, domain.Lane{ID: harness.CountingID(77), Key: "opus", Name: "Opus", AcceptsFrom: []string{}, Position: 1}); err != nil {
			t.Fatal(err)
		}
		_, saveErr := h.SaveLane(ctx, ownerCaller, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "haiku", Name: "Haiku"}})
		_, archiveErr := h.ArchiveLane(ctx, ownerCaller, ops.LaneArchiveInput{Key: "opus"})
		if !errors.Is(saveErr, errBroken) || !errors.Is(archiveErr, errBroken) {
			t.Errorf("%s: save %v, archive %v", fail, saveErr, archiveErr)
		}
	}
}

// TestAnArchivedLaneTakesNoNewTask is S-32 criterion 2 at the core: an archived lane refuses new
// tasks, and the tasks it holds stay readable. The property model covers lane.save and LN-3.
func TestAnArchivedLaneTakesNoNewTask(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.SaveLane(ctx, ownerCaller, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "sonnet", Name: "Sonnet"}}); err != nil {
		t.Fatal(err)
	}
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	_, err := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "x", "lane": "sonnet"}})
	if err != nil {
		t.Fatalf("a task into sonnet: %v", err)
	}
	if _, err = h.ArchiveLane(ctx, ownerCaller, ops.LaneArchiveInput{Key: "sonnet", Reason: new("retired")}); err != nil {
		t.Fatal(err)
	}
	if _, err = h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "y", "lane": "sonnet"}}); !isCode(err, domain.CodeValidationFailed) {
		t.Errorf("a task into an archived lane: %v", err)
	}
}
