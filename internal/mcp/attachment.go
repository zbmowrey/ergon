package mcp

import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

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
			add := attachmentWriter[ops.AttachmentAdd]{row: argTask, missing: "is required: the task's id or key", decode: transport.DecodeAttachmentAdd, do: core.AddAttachment}
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), OpenWorldHint: closedWorld}, add.handle)
		},
		ops.OpAttachmentUpdate: func(s *sdk.Server, e ops.Entry) {
			update := attachmentWriter[ops.AttachmentUpdate]{row: argAttachment, missing: "is required: the attachment's id", decode: transport.DecodeAttachmentEdit, do: core.UpdateAttachment}
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, update.handle)
		},
		ops.OpAttachmentRemove: func(s *sdk.Server, e ops.Entry) {
			remove := attachmentWriter[ops.AttachmentRemove]{row: argAttachment, missing: "is required: the attachment's id", decode: transport.DecodeAttachmentRemove, do: core.RemoveAttachment}
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, remove.handle)
		},
	}
}
