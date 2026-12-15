package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskMoved is a status move's result (05#7.2): the task. cancelled_attempt comes
// with claims (decision W2-24a).
type TaskMoved struct {
	Task TaskRef `json:"task"`
}

// moveTools are the status moves: task_close and task_reopen (T-23, T-24), task_ready (T-02, T-03),
// task_unready, task_block and task_unblock (T-04, T-20, T-21), task_decide_approval (AP-2) and
// review_accept and review_request_changes (T-18, T-19), which take on_behalf_of.
func moveTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	moved := &sdk.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: closedWorld}
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskClose: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskClose, core.CloseTask))
		},
		ops.OpTaskReopen: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskReopen, core.ReopenTask))
		},
		ops.OpTaskReady: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskReady, core.ReadyTask))
		},
		ops.OpTaskUnready: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskUnready, core.UnreadyTask))
		},
		ops.OpTaskBlock: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskBlock, core.BlockTask))
		},
		ops.OpTaskUnblock: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, moveTool(transport.DecodeTaskUnblock, core.UnblockTask))
		},
		ops.OpReviewAccept: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, relayedMoveTool(transport.DecodeReviewNote(ops.OpReviewAccept), core.AcceptReview))
		},
		ops.OpReviewRequestChanges: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, relayedMoveTool(transport.DecodeReviewNote(ops.OpReviewRequestChanges), core.RequestChanges))
		},
		ops.OpTaskDecideApproval: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, moved, relayedMoveTool(transport.DecodeTaskDecideApproval, core.DecideApproval))
		},
	}
}

// moveTool is the handler of a status move: the task, then the move's arguments as REST reads them.
func moveTool[In any](
	decode func(string, map[string]any) (In, error), do func(context.Context, domain.Caller, In) (domain.Task, error),
) handler[map[string]any, TaskMoved] {
	return relayedMoveTool(func(task string, args map[string]any) (In, string, error) {
		in, err := decode(task, args)
		return in, "", err
	}, do)
}

// relayedMoveTool is moveTool for a move that takes on_behalf_of, which the decoder returns (A-3).
func relayedMoveTool[In any](
	decode func(string, map[string]any) (In, string, error), do func(context.Context, domain.Caller, In) (domain.Task, error),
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
			in, c.OnBehalfOf, err = decode(task, args)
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
