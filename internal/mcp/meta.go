package mcp

import (
	"context"
	"encoding/json"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// MetaInput is meta_describe's arguments (05#8).
type MetaInput struct {
	Part string `json:"part,omitempty" jsonschema:"index (the default) lists the parts and their sizes; or enums, fields, limits or settings"`
}

// metaParts are the parts meta_describe answers, in order.
func metaParts() []string { return []string{"enums", partFields, "limits", "settings"} }

// partFields is the part with the task's fields.
const partFields = "fields"

func metaTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpMetaDescribe: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{Name: ToolName(e.Name), Description: e.Summary, Annotations: readOnly()},
				func(ctx context.Context, req *sdk.CallToolRequest, in MetaInput) (*sdk.CallToolResult, map[string]any, error) {
					c := caller(req)
					if in.Part != "" && in.Part != "index" && !slices.Contains(metaParts(), in.Part) {
						return toolError(ctx, c, invalid("part", domain.FieldNotAllowed, "must be index, enums, fields, limits or settings")), nil, nil
					}
					m, err := core.DescribeMeta(ctx, c)
					if err != nil {
						return toolError(ctx, c, err), nil, nil
					}
					parts := map[string]any{"enums": m.Enums, partFields: m.Fields, "limits": m.Limits, "settings": m.Settings}
					if in.Part != "" && in.Part != "index" {
						return nil, map[string]any{"api_version": m.APIVersion, in.Part: parts[in.Part]}, nil
					}
					index := make([]map[string]any, 0, len(parts))
					for _, name := range metaParts() {
						b, _ := json.Marshal(parts[name]) //nolint:errchkjson // the domain's tables always encode
						index = append(index, map[string]any{"part": name, "bytes": len(b)})
					}
					return nil, map[string]any{"api_version": m.APIVersion, "parts": index}, nil
				})
		},
	}
}
