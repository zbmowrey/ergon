package mcp

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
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
				failure := fmt.Errorf("%s panicked: %w\n%s", what, panicCause(p), callStack())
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

// callStack is the panicking goroutine's calls, a function and its line each. debug.Stack would
// add the words each call was passed, and a number among a tool's arguments would show there.
func callStack() string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)]) // from the panic on: not Callers, callStack or the deferred function
	var b strings.Builder
	for {
		f, more := frames.Next()
		fmt.Fprintf(&b, "%s\n\t%s:%d\n", f.Function, f.File, f.Line)
		if !more {
			return b.String()
		}
	}
}

// panicCause is what the log may say of a panic: the Go runtime's own message, else only the
// value's type, since a message built by the code that panicked may quote the call's arguments.
func panicCause(p any) error {
	if err, ok := p.(runtime.Error); ok {
		return err
	}
	return fmt.Errorf("a %T, not shown", p)
}
