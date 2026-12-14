package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskMoved is task_close's and task_reopen's result (05#7.2): the task. cancelled_attempt comes
// with claims (decision W2-24a).
type TaskMoved struct {
	Task TaskRef `json:"task"`
}

// closeTools are task_close and task_reopen.
func closeTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	moved := &sdk.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: closedWorld}
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskClose: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskClose, core.CloseTask))
		},
		ops.OpTaskReopen: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskReopen, core.ReopenTask))
		},
	}
}

// moveTool is the handler of a status move: the task, then the move's arguments as REST reads them.
func moveTool[In any](
	decode func(string, map[string]any) (In, error), do func(context.Context, domain.Caller, In) (domain.Task, error),
) handler[map[string]any, TaskMoved] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskMoved, error) {
		c := caller(req)
		_, key, err := rawArgs(args)
		delete(args, argIdempotencyKey)
		c.IdempotencyKey = key
		task, ok := args["task"].(string)
		delete(args, "task")
		if err == nil && !ok {
			err = invalid("task", domain.FieldRequired, "is required: the task's id or key")
		}
		var in In
		if err == nil {
			in, err = decode(task, args)
		}
		if err == nil {
			var got domain.Task
			if got, err = do(ctx, c, in); err == nil {
				return nil, TaskMoved{Task: refOf(got)}, nil
			}
		}
		return toolError(ctx, c, err), TaskMoved{}, nil
	}
}
