package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// argTask names the task an attachment goes on; argAttachment the attachment a write changes.
const (
	argTask       = "task"
	argAttachment = "attachment"
)

// attachmentWriter is how one attachment write reads its arguments: the argument naming the row
// it acts on and what its absence says, the decoder of the rest, and the core's call.
type attachmentWriter[I any] struct {
	row, missing string
	decode       func(string, map[string]json.RawMessage) (I, error)
	do           func(context.Context, domain.Caller, I) (ops.AttachmentAdded, error)
}

// handle is the tool's handler: it answers the attachment and its task.
func (w attachmentWriter[I]) handle(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, AttachmentAdded, error) {
	c := caller(req)
	raw, key, err := rawArgs(args)
	c.IdempotencyKey = key
	ref, ok := args[w.row].(string)
	delete(raw, w.row)
	var in I
	if err == nil && !ok {
		err = invalid(w.row, domain.FieldRequired, w.missing)
	}
	if err == nil {
		in, err = w.decode(ref, raw)
	}
	var got ops.AttachmentAdded
	if err == nil {
		got, err = w.do(ctx, c, in)
	}
	if err != nil {
		return toolError(ctx, c, err), AttachmentAdded{}, nil
	}
	return nil, AttachmentAdded{Attachment: transport.Compact(transport.AttachmentJSON(got.Attachment)), Task: refOf(got.Task)}, nil
}
