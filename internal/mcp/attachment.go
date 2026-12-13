package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// AttachmentAdded is attachment_add's result (05#7): the attachment, nulls left out, and the task
// it is on.
type AttachmentAdded struct {
	Attachment map[string]any `json:"attachment"`
	Task       TaskRef        `json:"task"`
}

func attachmentTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpAttachmentAdd: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), OpenWorldHint: closedWorld}, attachmentAdd(core))
		},
	}
}

// attachmentAdd is attachment_add's handler: the task, the kind, the fields of the kind.
func attachmentAdd(core *ops.Core) handler[map[string]any, AttachmentAdded] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, AttachmentAdded, error) {
		c := caller(req)
		raw, key, err := rawArgs(args)
		task, ok := args["task"].(string)
		delete(raw, "task")
		var in ops.AttachmentAdd
		if err == nil && !ok {
			err = invalid("task", domain.FieldRequired, "is required: the task's id or key")
		}
		if err == nil {
			in, err = transport.DecodeAttachmentAdd(task, raw)
		}
		if key != "" {
			c.IdempotencyKey = key
		}
		if err != nil {
			return toolError(ctx, c, err), AttachmentAdded{}, nil
		}
		got, err := core.AddAttachment(ctx, c, in)
		if err != nil {
			return toolError(ctx, c, err), AttachmentAdded{}, nil
		}
		return nil, AttachmentAdded{Attachment: transport.Compact(transport.AttachmentJSON(got.Attachment)), Task: refOf(got.Task)}, nil
	}
}
