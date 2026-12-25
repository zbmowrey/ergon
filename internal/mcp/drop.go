package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskDropped is task_drop's result (05#7.2): the task and, to a cascade, the tasks below it dropped
// with it. withdrawn_questions and cancelled_attempt are not reported yet (decision W2-36a).
type TaskDropped struct {
	Task            TaskRef   `json:"task"`
	DroppedChildren []TaskRef `json:"dropped_children,omitzero"`
}

func dropTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskDrop: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: closedWorld}, taskDrop(core))
		},
	}
}

// taskDrop is task_drop's handler: the task, then the rest as REST reads them.
func taskDrop(core *ops.Core) handler[map[string]any, TaskDropped] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskDropped, error) {
		c := caller(req)
		_, key, err := rawArgs(args)
		delete(args, argIdempotencyKey)
		c.IdempotencyKey = key
		task, ok := args["task"].(string)
		delete(args, "task")
		if err == nil && !ok {
			err = invalid("task", domain.FieldRequired, "is required: the task's id or key")
		}
		var in ops.TaskDrop
		if err == nil {
			in, err = transport.DecodeTaskDrop(task, args)
		}
		if err == nil {
			var got ops.Dropped
			if got, err = core.DropTask(ctx, c, in); err == nil {
				return nil, droppedOf(got, in.Cascade), nil
			}
		}
		return toolError(ctx, c, err), TaskDropped{}, nil
	}
}

func droppedOf(got ops.Dropped, cascade bool) TaskDropped {
	out := TaskDropped{Task: refOf(got.Task)}
	if cascade {
		out.DroppedChildren = make([]TaskRef, 0, len(got.Cascaded))
	}
	for _, t := range got.Cascaded {
		out.DroppedChildren = append(out.DroppedChildren, refOf(*t))
	}
	return out
}
