package mcp

import (
	"context"
	"maps"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// methodCallTool is the protocol's method of a tool call.
const methodCallTool = "tools/call"

// storableArgs refuses a tool call whose arguments, as written, hold text that decoding would
// change, and a read's, a prompt's included, that hold a NUL (ERG-1784). A write's NUL is the
// core's to refuse, after its own checks, and an uploaded file's text may hold one.
func storableArgs() sdk.Middleware {
	classes := toolClasses()
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if prompt, ok := req.(*sdk.GetPromptRequest); ok {
				if err := storablePrompt(prompt.Params.Arguments); err != nil {
					return nil, rpcError(ctx, callerOf(prompt.Extra), "", err)
				}
			}
			call, ok := req.(*sdk.CallToolRequest)
			if method != methodCallTool || !ok {
				return next(ctx, method, req)
			}
			if err := storableCall(classes[call.Params.Name], call.Params.Arguments); err != nil {
				return toolError(ctx, caller(call), err), nil
			}
			return next(ctx, method, req)
		}
	}
}

// storableCall is the refusal of a call's arguments, nil when they can be taken; class is the
// tool's, "" for a name no tool has, which is the SDK's to refuse.
func storableCall(class transport.Class, args []byte) error {
	bad := domain.ChangedByDecoding
	if class == transport.ClassRead {
		bad = domain.UnstorableJSON
	}
	if class == "" || !bad(args) {
		return nil
	}
	return invalid(domain.UnstorableMember(args, bad), domain.FieldMalformed, "must hold no NUL character or half of a surrogate pair, and be UTF-8")
}

// storablePrompt is the refusal of a prompt's arguments, the first by name that no store can hold.
func storablePrompt(args map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(args)) {
		if domain.Unstorable(args[name]) {
			return invalid(name, domain.FieldMalformed, "must hold no NUL character and be UTF-8")
		}
	}
	return nil
}
