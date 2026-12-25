package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// LinkEnd is one task of a link as MCP shows it (05#6): its key, title and status.
type LinkEnd struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// Link is a link on MCP (05#6): its id, kind, both tasks and the note, left out when none.
type Link struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	From LinkEnd `json:"from"`
	To   LinkEnd `json:"to"`
	Note *string `json:"note,omitempty"`
}

// LinkAdded is link_add's result (05#7.1): the link and the from task.
type LinkAdded struct {
	Link Link    `json:"link"`
	Task TaskRef `json:"task"`
}

// LinkRemoved is link_remove's result (05#7.1): the from task.
type LinkRemoved struct {
	Task TaskRef `json:"task"`
}

// LinkRemoveInput is link_remove's arguments.
type LinkRemoveInput struct {
	Link           string  `json:"link"`
	Reason         *string `json:"reason,omitempty"`
	IdempotencyKey string  `json:"idempotency_key,omitempty"`
}

func linkTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpLinkAdd: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), OpenWorldHint: closedWorld}, linkAdd(core))
		},
		ops.OpLinkRemove: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: closedWorld},
				func(ctx context.Context, req *sdk.CallToolRequest, in LinkRemoveInput) (*sdk.CallToolResult, LinkRemoved, error) {
					c := caller(req)
					c.IdempotencyKey = in.IdempotencyKey
					got, err := core.RemoveLink(ctx, c, ops.LinkRemove{Link: in.Link, Reason: in.Reason})
					if err != nil {
						return toolError(ctx, c, err), LinkRemoved{}, nil
					}
					return nil, LinkRemoved{Task: refOf(got.From)}, nil
				})
		},
	}
}

// linkAdd is link_add's handler: from, to, kind, note and reason, read as REST reads its body.
func linkAdd(core *ops.Core) handler[map[string]any, LinkAdded] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, LinkAdded, error) {
		c := caller(req)
		_, key, err := rawArgs(args)
		delete(args, argIdempotencyKey)
		c.IdempotencyKey = key
		var (
			in     domain.LinkInput
			reason *string
		)
		if err == nil {
			in, reason, err = transport.DecodeLinkAdd(args)
		}
		if err != nil {
			return toolError(ctx, c, err), LinkAdded{}, nil
		}
		got, err := core.AddLink(ctx, c, ops.LinkAdd{Link: in, Reason: reason})
		if err != nil {
			return toolError(ctx, c, err), LinkAdded{}, nil
		}
		end := func(t domain.Task) LinkEnd { return LinkEnd{Key: t.Key, Title: t.Title, Status: string(t.Status)} }
		l := Link{ID: got.Link.ID.String(), Kind: got.Link.Kind, From: end(got.From), To: end(got.To), Note: got.Link.Note}
		return nil, LinkAdded{Link: l, Task: refOf(got.From)}, nil
	}
}
