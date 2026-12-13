package mcp

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// rateTools counts each tools/call against the caller's actor's rate for the tool's kind, the
// same rates REST counts (04#11). A call past the rate is a retryable tool error rate_limited
// that says how long to wait; the other methods (initialize, tools/list) are not counted.
func rateTools(rates *transport.Rates) sdk.Middleware {
	classes := toolClasses()
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			p, ok := req.GetParams().(*sdk.CallToolParamsRaw)
			if method != "tools/call" || !ok || classes[p.Name] == "" {
				return next(ctx, method, req)
			}
			d := rates.Take(classes[p.Name], actorOf(req).String())
			if d.Allowed {
				return next(ctx, method, req)
			}
			return rateLimited(d), nil
		}
	}
}

// toolClasses is the rate each tool counts against: its operation's kind.
func toolClasses() map[string]transport.Class {
	classes := map[string]transport.Class{}
	for _, e := range ops.Catalogue() {
		if !offers(e, domain.SurfaceMCP) {
			continue
		}
		classes[ToolName(e.Name)] = transport.ClassWrite
		if e.Kind == ops.KindRead {
			classes[ToolName(e.Name)] = transport.ClassRead
		}
	}
	return classes
}

// actorOf is the actor the guard let through, as callerInfo handed it to the SDK.
func actorOf(req sdk.Request) uuid.UUID {
	var actor uuid.UUID
	if x := req.GetExtra(); x != nil && x.TokenInfo != nil {
		actor, _ = x.TokenInfo.Extra[extraActor].(uuid.UUID)
	}
	return actor
}

// rateLimited is the tool error of a call past its rate.
func rateLimited(d transport.Decision) *sdk.CallToolResult {
	lim := d.Limited()
	te := ToolError{Code: lim.Code, Message: lim.Detail, Retryable: true, Details: lim.Extra}
	text, _ := json.Marshal(te) //nolint:errchkjson // a ToolError of strings and numbers always encodes
	return &sdk.CallToolResult{IsError: true, StructuredContent: te, Content: []sdk.Content{&sdk.TextContent{Text: string(text)}}}
}
