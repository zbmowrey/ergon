package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// handler is a tool's typed handler: a refusal comes back as its result (toolError), else the
// output.
type handler[In, Out any] func(ctx context.Context, req *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error)

// addTool registers the operation's tool with the contract's schemas (PL-7, MCP-06). The SDK does
// not check the arguments against them: the adapter reads them and the core checks them, so a bad
// argument is refused with the codes of 02#16.4 like any other (PL-5). TS-5 holds each answer to
// the output schema.
func addTool[In, Out any](s *sdk.Server, e ops.Entry, ann *sdk.ToolAnnotations, h handler[In, Out]) {
	op, ok := contract.OperationNamed(e.Name)
	if !ok {
		panic("mcp: the contract does not state " + e.Name)
	}
	tool := &sdk.Tool{
		Name: ToolName(e.Name), Description: e.Summary, Annotations: ann,
		InputSchema: op.Args(domain.SurfaceMCP), OutputSchema: op.ToolResult(),
	}
	s.AddTool(tool, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		var in In
		if err := decodeArgs(req.Params.Arguments, &in); err != nil {
			return toolError(ctx, caller(req), err), nil
		}
		if e.Kind == ops.KindWrite && !keyed(req.Params.Arguments) {
			return toolError(ctx, caller(req), invalid(argIdempotencyKey, domain.FieldRequired,
				"is required on every write: a fresh key for each call, the same key only to retry it (OP-4)")), nil
		}
		if name, found := nulArgument(req.Params.Arguments); found && e.Kind == ops.KindRead {
			return toolError(ctx, caller(req), invalid(name, domain.FieldMalformed, "must not hold a NUL character")), nil
		}
		res, out, err := h(ctx, req, in)
		if res != nil || err != nil {
			return res, err
		}
		b, err := json.Marshal(out)
		if err != nil {
			return nil, errors.Join(errors.New("mcp: a result did not encode"), err)
		}
		return &sdk.CallToolResult{StructuredContent: json.RawMessage(b), Content: []sdk.Content{&sdk.TextContent{Text: string(b)}}}, nil
	})
}

// nulArgument is the first argument, by name, with a NUL character in it: no stored text has one, and
// PostgreSQL answers a filter that does with an error.
func nulArgument(raw json.RawMessage) (string, bool) {
	var args map[string]any
	if json.Unmarshal(raw, &args) != nil {
		return "", false
	}
	for _, name := range slices.Sorted(maps.Keys(args)) {
		if holdsNUL(args[name]) {
			return name, true
		}
	}
	return "", false
}

func holdsNUL(v any) bool {
	switch v := v.(type) {
	case string:
		return strings.ContainsRune(v, 0)
	case []any:
		return slices.ContainsFunc(v, holdsNUL)
	}
	return false
}

// keyed reports whether a write's arguments carry a non-empty idempotency key (05#5.3, W2-25c).
func keyed(raw json.RawMessage) bool {
	var args struct {
		Key string `json:"idempotency_key"`
	}
	return json.Unmarshal(raw, &args) == nil && args.Key != ""
}

// decodeArgs reads a tool's arguments into v. A typed argument list refuses a name it does not
// have; a value of the wrong JSON type is named with wrong_type.
func decodeArgs(raw json.RawMessage, v any) error {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, open := v.(*map[string]any); !open {
		d.DisallowUnknownFields()
	}
	err := d.Decode(v)
	var typeErr *json.UnmarshalTypeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typeErr):
		return invalid(typeErr.Field, domain.FieldWrongType, "is a JSON "+typeErr.Value+", which this argument does not take")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		name := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return invalid(name, domain.FieldUnknown, "is not an argument of this tool")
	}
	return invalid("", domain.FieldMalformed, "the arguments are not a JSON object")
}
