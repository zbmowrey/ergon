package mcp

import (
	"context"
	"encoding/json"
	"errors"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskBundleInput is task_bundle's arguments (05#8).
type TaskBundleInput struct {
	Task     string `json:"task"`
	MaxBytes int    `json:"max_bytes,omitempty"`
	Format   string `json:"format,omitempty"`
}

func bundleTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskBundle: func(s *sdk.Server, e ops.Entry) { addTool(s, e, readOnly(), taskBundle(core)) },
	}
}

// taskBundle is task_bundle's handler: the bundle within max_bytes (64 KB unless asked), or with
// format brief the Markdown as the text block and {key, brief, truncated} (FX-23).
func taskBundle(core *ops.Core) handler[TaskBundleInput, transport.BundleJSON] {
	return func(ctx context.Context, req *sdk.CallToolRequest, in TaskBundleInput) (*sdk.CallToolResult, transport.BundleJSON, error) {
		c := caller(req)
		if in.Format != "" && in.Format != transport.FormatJSON && in.Format != transport.FormatBrief {
			return toolError(ctx, c, invalid("format", domain.FieldNotAllowed, "must be json or brief")), transport.BundleJSON{}, nil
		}
		got, err := core.ReadBundle(ctx, c, ops.TaskBundle{Task: in.Task, MaxBytes: in.MaxBytes})
		if err != nil {
			return toolError(ctx, c, err), transport.BundleJSON{}, nil
		}
		if in.Format != transport.FormatBrief {
			return nil, transport.BundleBody(got, domain.SurfaceMCP), nil
		}
		doc, cuts := transport.BriefBody(got, domain.SurfaceMCP)
		out := map[string]any{"key": got.Bundle.Task.Key, "brief": doc}
		if len(cuts) > 0 {
			out["truncated"] = cuts
		}
		b, err := json.Marshal(out)
		if err != nil {
			return nil, transport.BundleJSON{}, errors.Join(errors.New("mcp: a brief did not encode"), err)
		}
		return &sdk.CallToolResult{StructuredContent: json.RawMessage(b), Content: []sdk.Content{&sdk.TextContent{Text: doc}}}, transport.BundleJSON{}, nil
	}
}
