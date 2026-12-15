package mcp

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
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
	needs := map[string]domain.Capability{}
	for _, p := range prompts(core) {
		needs[p.def.Name] = p.needs
	}
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			res, err := next(ctx, method, req)
			if err != nil || !listed(res) {
				return res, err
			}
			caps, err := core.Capabilities(ctx, callerOf(req.GetExtra()))
			if err != nil {
				slog.ErrorContext(ctx, "mcp: the caller's capabilities could not be read", "error", err)
				return nil, errors.New("ergon could not read what the caller may do; retry")
			}
			reads := slices.Contains(caps, domain.CapRead)
			switch list := res.(type) {
			case *sdk.ListToolsResult:
				list.Tools = slices.DeleteFunc(list.Tools, func(t *sdk.Tool) bool {
					e, ok := entries[t.Name]
					return !ok || !e.Allows(caps)
				})
				list.CacheScope = scopePrivate
			case *sdk.ListPromptsResult: // a prompt is shown to a caller who holds what it needs (05#12)
				list.Prompts = slices.DeleteFunc(list.Prompts, func(p *sdk.Prompt) bool { return !slices.Contains(caps, needs[p.Name]) })
				list.CacheScope = scopePrivate
			case *sdk.ListResourcesResult: // resources are reads (05#11)
				list.Resources = slices.DeleteFunc(list.Resources, func(*sdk.Resource) bool { return !reads })
				list.CacheScope = scopePrivate
			case *sdk.ListResourceTemplatesResult:
				list.ResourceTemplates = slices.DeleteFunc(list.ResourceTemplates, func(*sdk.ResourceTemplate) bool { return !reads })
				list.CacheScope = scopePrivate
			}
			return res, nil
		}
	}
}

// scopePrivate marks a list that differs by caller: no intermediary may serve it to another.
const scopePrivate = "private"

// listed reports whether res is a list the caller's capabilities filter.
func listed(res sdk.Result) bool {
	switch res.(type) {
	case *sdk.ListToolsResult, *sdk.ListPromptsResult, *sdk.ListResourcesResult, *sdk.ListResourceTemplatesResult:
		return true
	}
	return false
}
