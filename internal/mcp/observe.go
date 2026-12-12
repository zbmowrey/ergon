package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Tool call outcomes, the outcome label of ergon_mcp_tool_calls_total (10#7).
const (
	OutcomeOK      = "ok"
	OutcomeRefused = "refused"
	OutcomeError   = "error"
)

// observeTools tells on of every tools/call: the tool's name, kept to the names the catalogue
// offers so a caller cannot grow the label set, and how the call ended.
func observeTools(on func(tool, outcome string)) sdk.Middleware {
	known := map[string]bool{}
	for _, e := range ops.Catalogue() {
		if offers(e, domain.SurfaceMCP) {
			known[ToolName(e.Name)] = true
		}
	}
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			res, err := next(ctx, method, req)
			if method != "tools/call" {
				return res, err
			}
			tool := "unknown"
			if p, ok := req.GetParams().(*sdk.CallToolParamsRaw); ok && known[p.Name] {
				tool = p.Name
			}
			on(tool, toolOutcome(res, err))
			return res, err
		}
	}
}

// toolOutcome is error for a protocol error or an internal or unavailable tool error, refused
// for any other tool error (a refusal with its code), and ok otherwise.
func toolOutcome(res sdk.Result, err error) string {
	if err != nil {
		return OutcomeError
	}
	r, ok := res.(*sdk.CallToolResult)
	if !ok || !r.IsError {
		return OutcomeOK
	}
	if te, ok := r.StructuredContent.(ToolError); ok && te.Code != "internal" && te.Code != "unavailable" {
		return OutcomeRefused
	}
	return OutcomeError
}
