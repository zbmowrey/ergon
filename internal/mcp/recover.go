package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain/panics"
)

// recoverCalls answers a request whose handling panics as the internal error it is, in the form of
// its method: a tool error, or a JSON-RPC error for a resource, a prompt or a list. The SDK
// handles each request on a goroutine of its own, so without this the panic ends the process and
// every caller's connection with it (ERG-2225).
func recoverCalls() sdk.Middleware {
	classes := toolClasses()
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (res sdk.Result, err error) {
			defer func() {
				p := recover()
				if p == nil {
					return
				}
				call, isTool := req.(*sdk.CallToolRequest)
				what := method
				if isTool && classes[call.Params.Name] != "" {
					what += " " + call.Params.Name
				}
				failure := fmt.Errorf("%s panicked: %w\n%s", what, panics.Cause(p), panics.Stack())
				if isTool {
					res, err = toolError(ctx, caller(call), failure), nil
					return
				}
				res, err = nil, rpcError(ctx, callerOf(req.GetExtra()), "", failure)
			}()
			return next(ctx, method, req)
		}
	}
}
