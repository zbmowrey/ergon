package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestTheLaneATaskNamesMustTakeTasks: S-32 criterion 2's filing half; lane.list lists the open lanes.
func TestTheLaneATaskNamesMustTakeTasks(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	if _, err := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "x", "lane": domain.LaneAny}}); err != nil {
		t.Fatalf("a task into any: %v", err)
	}
	if _, err := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "y", "lane": "nowhere"}}); !isCode(err, domain.CodeValidationFailed) {
		t.Errorf("a task into no lane: %v", err)
	}
	lanes, err := h.ListLanes(ctx, agent, false)
	if err != nil || len(lanes) != 1 || lanes[0].Key != domain.LaneAny {
		t.Fatalf("lanes: %+v %v", lanes, err)
	}
}
