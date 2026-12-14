package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskTagged is task_tag's and task_untag's result (05#7.1): the task and its whole tag set after.
type TaskTagged struct {
	Task TaskRef  `json:"task"`
	Tags []string `json:"tags"`
}

// taskTagTools are task_tag (adds only) and task_untag; repeating either changes nothing (05#5.7).
func taskTagTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskTag: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), IdempotentHint: true, OpenWorldHint: closedWorld}, retag(core, ops.OpTaskTag))
		},
		ops.OpTaskUntag: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, retag(core, ops.OpTaskUntag))
		},
	}
}

// retag is the handler of both: the task, the tags (REST's names; decision W2-27c) and the reason.
func retag(core *ops.Core, op string) handler[map[string]any, TaskTagged] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskTagged, error) {
		c := caller(req)
		_, key, err := rawArgs(args)
		delete(args, argIdempotencyKey)
		c.IdempotencyKey = key
		task, ok := args["task"].(string)
		delete(args, "task")
		if err == nil && !ok {
			err = invalid("task", domain.FieldRequired, "is required: the task's id or key")
		}
		var in ops.TaskTagInput
		if err == nil {
			in, err = transport.DecodeTaskTag(op, task, "tags", args)
		}
		if err != nil {
			return toolError(ctx, c, err), TaskTagged{}, nil
		}
		do := core.TagTask
		if op == ops.OpTaskUntag {
			do = core.UntagTask
		}
		got, err := do(ctx, c, in)
		if err != nil {
			return toolError(ctx, c, err), TaskTagged{}, nil
		}
		return nil, TaskTagged{Task: refOf(got), Tags: append([]string{}, got.Tags...)}, nil
	}
}
