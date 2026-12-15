package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// actorHold is actor_hold and actor_unhold (05#7.5): the actor's handle and a reason.
func actorHold(do func(context.Context, domain.Caller, ops.ActorHoldInput) (domain.Actor, error)) handler[map[string]any, map[string]any] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, map[string]any, error) {
		c, err := writeCaller(req, args)
		if err != nil {
			return toolError(ctx, c, err), nil, nil
		}
		in, err := transport.DecodeActorHold(args)
		if err != nil {
			return toolError(ctx, c, err), nil, nil
		}
		got, err := do(ctx, c, in)
		if err != nil {
			return toolError(ctx, c, err), nil, nil
		}
		return nil, transport.Compact(transport.ActorJSON(got)), nil
	}
}
