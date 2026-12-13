package mcp

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// listTools filters tools/list to the tools the caller may call (MCP-05): each tool's operation
// must be allowed by the caller's capabilities, its actor's narrowed by its token's scopes. Every
// tool stays registered, so a tool left out of the list and called anyway reaches the core, which
// refuses it forbidden naming the capability (05#4). Rules that depend on the row are checked at
// call time, so a listed tool can still refuse. The list differs by caller, so it is marked
// private: no intermediary may serve one caller's list to another.
func listTools(core *ops.Core) sdk.Middleware {
	entries := map[string]ops.Entry{}
	for _, e := range ops.Catalogue() {
		if onMCP(e) {
			entries[ToolName(e.Name)] = e
		}
	}
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			res, err := next(ctx, method, req)
			list, ok := res.(*sdk.ListToolsResult)
			if err != nil || method != "tools/list" || !ok {
				return res, err
			}
			caps, err := core.Capabilities(ctx, callerOf(req.GetExtra()))
			if err != nil {
				slog.ErrorContext(ctx, "mcp: the caller's capabilities could not be read", "error", err)
				return nil, errors.New("ergon could not read what the caller may do; retry")
			}
			list.Tools = slices.DeleteFunc(list.Tools, func(t *sdk.Tool) bool {
				e, ok := entries[t.Name]
				return !ok || !e.Allows(caps)
			})
			list.CacheScope = "private"
			return list, nil
		}
	}
}
