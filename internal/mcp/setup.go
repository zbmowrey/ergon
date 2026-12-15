package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// The set-up reads on MCP (05#14): the writes are REST and dashboard only (MCP-16).

// Items is a list tool's result; NextCursor is set when a later page has more.
type Items struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor,omitempty"`
}

// NoArgs is the arguments of a tool that takes none.
type NoArgs struct{}

func readOnly() *sdk.ToolAnnotations {
	return &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: closedWorld}
}

func actorTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpActorList: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(),
				func(ctx context.Context, req *sdk.CallToolRequest, _ NoArgs) (*sdk.CallToolResult, Items, error) {
					c := caller(req)
					actors, err := core.ListActors(ctx, c)
					if err != nil {
						return toolError(ctx, c, err), Items{}, nil
					}
					out := Items{Items: make([]map[string]any, 0, len(actors))}
					for _, a := range actors {
						out.Items = append(out.Items, transport.Compact(transport.ActorJSON(a)))
					}
					return nil, out, nil
				})
		},
		ops.OpActorHold: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, actorHold(core.HoldActor))
		},
		ops.OpActorUnhold: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, actorHold(core.UnholdActor))
		},
		ops.OpActorMe: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(),
				func(ctx context.Context, req *sdk.CallToolRequest, _ NoArgs) (*sdk.CallToolResult, map[string]any, error) {
					c := caller(req)
					me, err := core.Me(ctx, c)
					if err != nil {
						return toolError(ctx, c, err), nil, nil
					}
					out := transport.Compact(transport.MeJSON(me.Actor, me.Credential, me.Capabilities))
					out["actor"] = transport.Compact(transport.ActorJSON(me.Actor))
					return nil, out, nil
				})
		},
	}
}
