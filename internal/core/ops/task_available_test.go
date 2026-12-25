package ops_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestTaskGetNamesTheOperationsTheBundleNames: for one caller and state, task.get and task.bundle
// name the same operations, narrowed by the state (ERG-2348); MCP names none it has no tool for.
func TestTaskGetNamesTheOperationsTheBundleNames(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	key := file(t, h, ownerCaller, 1)[0]
	onMCP := ownerCaller
	onMCP.Surface = domain.SurfaceMCP
	reader := domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceAPI, Scopes: []domain.Capability{domain.CapRead}}

	names(t, h, ownerCaller, key, ops.OpTaskUpdate, ops.OpTaskReady, ops.OpTaskClose, not+ops.OpTaskReopen, not+ops.OpTaskDelete, not+ops.OpTaskDecideApproval)
	names(t, h, reader, key, ops.OpTaskGet, ops.OpCommentList, not+ops.OpTaskReady, not+ops.OpCommentAdd)
	if _, err := h.CloseTask(ctx, ownerCaller, ops.TaskClose{Task: key, Reason: new("done by hand")}); err != nil {
		t.Fatal(err)
	}
	names(t, h, ownerCaller, key, ops.OpCommentAdd, ops.OpTaskReopen, ops.OpTaskDelete, not+ops.OpTaskReady, not+ops.OpTaskClose, not+ops.OpTaskRestore)
	names(t, h, onMCP, key, ops.OpTaskReopen, not+ops.OpTaskDelete)
	if _, err := h.DeleteTask(ctx, ownerCaller, ops.TaskDeletion{Task: key, Reason: new("filed twice")}); err != nil {
		t.Fatal(err)
	}
	names(t, h, ownerCaller, key, ops.OpTaskRestore, not+ops.OpTaskDelete)
}

// not marks an operation names wants left out.
const not = "not "

// names wants c's operations on key, the same from both reads, to hold each of want, or lack it.
func names(t *testing.T, h harness.Core, c domain.Caller, key string, want ...string) {
	t.Helper()
	got, err := h.GetTaskWith(context.Background(), c, key, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.ReadBundle(context.Background(), c, ops.TaskBundle{Task: key})
	if err != nil || !slices.Equal(got.Operations, b.Bundle.Operations) {
		t.Errorf("task.get names %v, task.bundle %v (%v)", got.Operations, b.Bundle.Operations, err)
	}
	for _, w := range want {
		op, absent := strings.CutPrefix(w, not)
		if slices.Contains(got.Operations, op) == absent {
			t.Errorf("%s on %s names %v; want %s", got.Task.Status, c.Surface, got.Operations, w)
		}
	}
}
