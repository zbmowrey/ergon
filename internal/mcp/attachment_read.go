package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// AttachmentGetInput is attachment_get's arguments.
type AttachmentGetInput struct {
	Attachment string `json:"attachment"`
}

func attachmentReadTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpAttachmentList:     func(s *sdk.Server, e ops.Entry) { addTool(s, e, readOnly(), attachmentList(core)) },
		ops.OpAttachmentDownload: func(s *sdk.Server, e ops.Entry) { addTool(s, e, readOnly(), attachmentDownload(core)) },
		ops.OpAttachmentUpload: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), IdempotentHint: true, OpenWorldHint: closedWorld}, attachmentUpload(core))
		},
		ops.OpAttachmentGet: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, in AttachmentGetInput) (*sdk.CallToolResult, map[string]any, error) {
				c := caller(req)
				got, err := core.GetAttachment(ctx, c, in.Attachment)
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.Compact(transport.AttachmentJSON(got)), nil
			})
		},
	}
}
