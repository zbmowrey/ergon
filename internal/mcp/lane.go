package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// LaneListInput is lane_list's arguments.
type LaneListInput struct {
	IncludeArchived bool `json:"include_archived,omitempty" jsonschema:"list archived lanes too"`
}

func laneTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpLaneList: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{Name: ToolName(e.Name), Description: e.Summary, Annotations: readOnly()},
				func(ctx context.Context, req *sdk.CallToolRequest, in LaneListInput) (*sdk.CallToolResult, Items, error) {
					c := caller(req)
					lanes, err := core.ListLanes(ctx, c, in.IncludeArchived)
					if err != nil {
						return toolError(ctx, c, err), Items{}, nil
					}
					out := Items{Items: make([]map[string]any, 0, len(lanes))}
					for _, l := range lanes {
						out.Items = append(out.Items, transport.Compact(transport.LaneJSON(l)))
					}
					return nil, out, nil
				})
		},
	}
}
