package mcp

import (
	"bytes"
	"context"
	"encoding/json"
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
				if err := storablePrompt(prompt.Params.Arguments, writtenBody(prompt.Extra)); err != nil {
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

// writtenBody is the request's body as the caller wrote it, nil when the server is not behind New.
func writtenBody(x *sdk.RequestExtra) []byte {
	if x == nil || x.TokenInfo == nil {
		return nil
	}
	b, ok := x.TokenInfo.Extra[extraBody].(*bytes.Buffer)
	if !ok {
		return nil
	}
	return b.Bytes()
}

// storablePrompt is the refusal of a prompt's arguments, the first by name that no store can hold
// or that decoding the body changed.
func storablePrompt(args map[string]string, body []byte) error {
	if domain.ChangedByDecoding(body) {
		var call struct {
			Params struct {
				Arguments json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		_ = json.Unmarshal(body, &call) // only to name the argument: the SDK has read the body already
		return invalid(domain.UnstorableMember(call.Params.Arguments, domain.ChangedByDecoding), domain.FieldMalformed, "must hold no half of a surrogate pair and be UTF-8")
	}
	for _, name := range slices.Sorted(maps.Keys(args)) {
		if domain.Unstorable(args[name]) {
			return invalid(name, domain.FieldMalformed, "must hold no NUL character and be UTF-8")
		}
	}
	return nil
}
