package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskRef is what a write returns of its task (05#6): enough to act on it next without a read.
type TaskRef struct {
	ID           string `json:"id"`
	Key          string `json:"key"`
	Status       string `json:"status"`
	Version      int64  `json:"version"`
	LastEventSeq int64  `json:"last_event_seq"`
}

// TaskCreated is task_create's result.
type TaskCreated struct {
	Task TaskRef `json:"task"`
}

// TaskGetInput is task_get's arguments.
type TaskGetInput struct {
	Task string `json:"task" jsonschema:"the task's id or key"`
}

func refOf(t domain.Task) TaskRef {
	return TaskRef{ID: t.ID.String(), Key: t.Key, Status: string(t.Status), Version: t.Version, LastEventSeq: t.LastEventSeq}
}

// The common arguments of every write (05#5.3), beside the operation's own.
const (
	argIdempotencyKey = "idempotency_key"
	argReason         = "reason"
)

var closedWorld = new(bool) //nolint:gochecknoglobals // openWorldHint false on every tool (05#5.7); a pointer the SDK only reads

func taskTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskCreate: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{
				Name: ToolName(e.Name), Description: e.Summary,
				Annotations: &sdk.ToolAnnotations{DestructiveHint: new(bool), OpenWorldHint: closedWorld},
			}, func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskCreated, error) {
				c := caller(req)
				in, key, err := taskInput(args)
				if err != nil {
					return toolError(ctx, c, err), TaskCreated{}, nil
				}
				if key != "" {
					c.IdempotencyKey = key
				}
				t, err := core.CreateTask(ctx, c, in)
				if err != nil {
					return toolError(ctx, c, err), TaskCreated{}, nil
				}
				return nil, TaskCreated{Task: refOf(t)}, nil
			})
		},
		ops.OpTaskGet: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{
				Name: ToolName(e.Name), Description: e.Summary,
				Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: closedWorld},
			}, func(ctx context.Context, req *sdk.CallToolRequest, in TaskGetInput) (*sdk.CallToolResult, map[string]any, error) {
				c := caller(req)
				t, err := core.GetTask(ctx, c, in.Task)
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.Compact(transport.TaskJSON(t)), nil
			})
		},
	}
}

// taskInput splits task_create's arguments into the task's fields, the reason and the
// idempotency key, which travels as an argument on MCP (05#5.3).
func taskInput(args map[string]any) (ops.TaskInput, string, error) {
	raw := make(map[string]json.RawMessage, len(args))
	for name, v := range args {
		b, err := json.Marshal(v)
		if err != nil {
			return ops.TaskInput{}, "", invalid(name, domain.FieldWrongType, "is not a JSON value")
		}
		raw[name] = b
	}
	var (
		in  ops.TaskInput
		key string
	)
	if b, ok := raw[argIdempotencyKey]; ok {
		delete(raw, argIdempotencyKey)
		if json.Unmarshal(b, &key) != nil {
			return in, "", invalid(argIdempotencyKey, domain.FieldWrongType, "must be a string")
		}
	}
	if b, ok := raw[argReason]; ok {
		delete(raw, argReason)
		if json.Unmarshal(b, &in.Reason) != nil {
			return in, "", invalid(argReason, domain.FieldWrongType, "must be a string")
		}
	}
	fields, err := transport.DecodeTaskInput(raw)
	in.Fields = fields
	return in, key, err
}
