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
	Part string `json:"part,omitempty"`
}

// metaParts are the parts meta_describe answers, in order.
func metaParts() []string {
	return []string{"enums", partFields, "limits", "settings", "rules", "tools"}
}

// partFields is the part with the task's fields.
const partFields = "fields"

func metaTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpMetaDescribe: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(),
				func(ctx context.Context, req *sdk.CallToolRequest, in MetaInput) (*sdk.CallToolResult, map[string]any, error) {
					c := caller(req)
					if in.Part != "" && in.Part != "index" && !slices.Contains(metaParts(), in.Part) {
						return toolError(ctx, c, invalid("part", domain.FieldNotAllowed, "must be index, enums, fields, limits, settings, rules or tools")), nil, nil
					}
					m, err := core.DescribeMeta(ctx, c)
					if err != nil {
						return toolError(ctx, c, err), nil, nil
					}
					parts := map[string]any{
						"enums": m.Enums, partFields: m.Fields, "limits": m.Limits, "settings": m.Settings, "rules": m.Rules, "tools": toolsPart(),
					}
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

// toolsPart is meta_describe's tools part (05#8): each tool with its operation, whether it reads
// or writes and the capability it needs, for a client that loads tool schemas only when asked.
func toolsPart() []map[string]any {
	var out []map[string]any
	for _, e := range ops.Catalogue() {
		if onMCP(e) {
			out = append(out, map[string]any{
				"name": ToolName(e.Name), "operation": e.Name, "kind": string(e.Kind), "needs": string(e.Needs), "description": e.Summary,
			})
		}
	}
	return out
}
