package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskPlaced is task_move's result (05#7.2): the task and its priority, which a move next to a task
// of another priority changes (OR-2).
type TaskPlaced struct {
	Task     TaskRef         `json:"task"`
	Priority domain.Priority `json:"priority"`
}

func placeTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskMove: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, taskMove(core))
		},
	}
}

// taskMove is task_move's handler: the task, then before, after, top or bottom, expected_version
// and reason as REST reads them.
func taskMove(core *ops.Core) handler[map[string]any, TaskPlaced] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskPlaced, error) {
		c := caller(req)
		raw, key, err := rawArgs(args)
		c.IdempotencyKey = key
		task, ok := args["task"].(string)
		delete(raw, "task")
		if err == nil && !ok {
			err = invalid("task", domain.FieldRequired, "is required: the task's id or key")
		}
		var in ops.TaskMove
		if err == nil {
			in, err = transport.DecodeTaskMove(task, raw)
		}
		if err == nil {
			var got domain.Task
			if got, err = core.MoveTask(ctx, c, in); err == nil {
				return nil, TaskPlaced{Task: refOf(got), Priority: got.Priority}, nil
			}
		}
		return toolError(ctx, c, err), TaskPlaced{}, nil
	}
}
