package mcp

import (
	"bytes"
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

// TaskCreated is task_create's result: the task and the link to its detail pane (P-01).
type TaskCreated struct {
	Task TaskRef `json:"task"`
	URL  string  `json:"url"`
}

// TaskUpdated is task_update's result (05#7.1).
type TaskUpdated struct {
	Task            TaskRef  `json:"task"`
	Changed         []string `json:"changed"`
	ApprovalCleared bool     `json:"approval_cleared"`
}

// TaskGetInput is task_get's arguments.
type TaskGetInput struct {
	Task    string   `json:"task"`
	Include []string `json:"include,omitempty"`
	View    string   `json:"view,omitempty"`
}

func refOf(t domain.Task) TaskRef {
	return TaskRef{ID: t.ID.String(), Key: t.Key, Status: string(t.Status), Version: t.Version, LastEventSeq: t.LastEventSeq}
}

// The common arguments of every write (05#5.3), beside the operation's own.
const (
	argIdempotencyKey = "idempotency_key"
	argReason         = "reason"
	argCustom         = "custom"
)

var closedWorld = new(bool) //nolint:gochecknoglobals // openWorldHint false on every tool (05#5.7); a pointer the SDK only reads

func taskTools(core *ops.Core, appURL string) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskCreate: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), OpenWorldHint: closedWorld}, func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskCreated, error) {
				c := caller(req)
				in, key, err := taskInput(args, req.Params.Arguments)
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
				return nil, TaskCreated{Task: refOf(t), URL: transport.TaskURL(appURL, t.Key)}, nil
			})
		},
		ops.OpTaskCreateBatch: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), OpenWorldHint: closedWorld}, taskCreateBatch(core))
		},
		ops.OpTaskUpdate: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, taskUpdate(core))
		},
		ops.OpTaskGet: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: closedWorld}, taskGet(core, appURL))
		},
	}
}

// taskGet is task_get's handler: the task with include's lists, or with view summary its summary
// view (P-20).
func taskGet(core *ops.Core, appURL string) handler[TaskGetInput, map[string]any] {
	return func(ctx context.Context, req *sdk.CallToolRequest, in TaskGetInput) (*sdk.CallToolResult, map[string]any, error) {
		c := caller(req)
		include, problem := transport.ParseInclude(in.Include)
		summary, field, viewProblem := transport.ParseView(in.View, include)
		switch {
		case problem != "":
			return toolError(ctx, c, invalid("include", domain.FieldNotAllowed, problem)), nil, nil
		case viewProblem != "":
			return toolError(ctx, c, invalid(field, domain.FieldNotAllowed, viewProblem)), nil, nil
		case summary:
			got, err := core.SummarizeTask(ctx, c, in.Task)
			if err != nil {
				return toolError(ctx, c, err), nil, nil
			}
			return nil, transport.Compact(transport.TaskSummaryViewJSON(got, appURL)), nil
		}
		got, err := core.GetTaskWith(ctx, c, in.Task, include)
		if err != nil {
			return toolError(ctx, c, err), nil, nil
		}
		out := transport.Compact(transport.TaskWithJSON(got, domain.SurfaceMCP))
		if got.Comments != nil { // within comment_list's bytes (05#9.2)
			page := commentPage(ops.CommentPage{Comments: got.Comments, More: got.MoreComments})
			out[ops.IncludeComments] = page.Items
			if page.NextCursor != "" {
				out[transport.KeyCommentsNext] = page.NextCursor
			}
		}
		return nil, out, nil
	}
}

// taskUpdate is task_update's handler: the task, its fields, and the call's own arguments.
func taskUpdate(core *ops.Core) handler[map[string]any, TaskUpdated] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskUpdated, error) {
		c := caller(req)
		raw, key, err := rawArgs(args)
		keepCustom(raw, req.Params.Arguments)
		task, ok := args["task"].(string)
		delete(raw, "task")
		var in ops.TaskUpdate
		if err == nil && !ok {
			err = invalid("task", domain.FieldRequired, "is required: the task's id or key")
		}
		if err == nil {
			in, c.OnBehalfOf, err = transport.DecodeTaskUpdate(task, raw)
		}
		if key != "" {
			c.IdempotencyKey = key
		}
		if err != nil {
			return toolError(ctx, c, err), TaskUpdated{}, nil
		}
		got, err := core.UpdateTask(ctx, c, in)
		if err != nil {
			return toolError(ctx, c, err), TaskUpdated{}, nil
		}
		return nil, TaskUpdated{Task: refOf(got.Task), Changed: got.Changed, ApprovalCleared: got.ApprovalCleared}, nil
	}
}

// taskInput splits task_create's arguments into the task's fields, the reason and the
// idempotency key, which travels as an argument on MCP (05#5.3).
func taskInput(args map[string]any, written json.RawMessage) (ops.TaskInput, string, error) {
	var in ops.TaskInput
	raw, key, err := rawArgs(args)
	if err != nil {
		return in, "", err
	}
	keepCustom(raw, written)
	if b, ok := raw[argReason]; ok {
		delete(raw, argReason)
		if json.Unmarshal(b, &in.Reason) != nil {
			return in, "", invalid(argReason, domain.FieldWrongType, "must be a string")
		}
	}
	if in.Inherit, err = transport.DecodeInherit(raw); err != nil {
		return in, key, err
	}
	fields, err := transport.DecodeTaskInput(raw)
	in.Fields = fields
	return in, key, err
}

// keepCustom puts custom back into a task's fields with its numbers as the caller wrote them: args
// holds them as float64, which rounds a large integer and makes a tiny number 0 (ERG-1794). The rest
// is encoded as rawArgs does, so a retry that orders its keys otherwise is still the same call.
func keepCustom(raw map[string]json.RawMessage, written json.RawMessage) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(written, &fields) != nil || raw == nil {
		return
	}
	var custom any
	d := json.NewDecoder(bytes.NewReader(fields[argCustom]))
	d.UseNumber()
	if d.Decode(&custom) != nil { // not sent
		return
	}
	if b, err := json.Marshal(custom); err == nil {
		raw[argCustom] = b
	}
}

// rawArgs is a write tool's arguments as JSON by name, without the idempotency key, which it
// returns: the key travels as an argument on MCP (05#5.3).
func rawArgs(args map[string]any) (map[string]json.RawMessage, string, error) {
	raw := make(map[string]json.RawMessage, len(args))
	for name, v := range args {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, "", invalid(name, domain.FieldWrongType, "is not a JSON value")
		}
		raw[name] = b
	}
	var key string
	if b, ok := raw[argIdempotencyKey]; ok {
		delete(raw, argIdempotencyKey)
		if json.Unmarshal(b, &key) != nil {
			return nil, "", invalid(argIdempotencyKey, domain.FieldWrongType, "must be a string")
		}
	}
	return raw, key, nil
}
