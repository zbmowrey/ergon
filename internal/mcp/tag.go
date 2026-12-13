package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TagListInput is tag_list's arguments.
type TagListInput struct {
	After string `json:"after,omitempty" jsonschema:"the last tag name of the previous page"`
	Limit int    `json:"limit,omitempty" jsonschema:"how many tags, 50 unless asked, at most 200"`
}

func tagTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTagList: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{Name: ToolName(e.Name), Description: e.Summary, Annotations: readOnly()},
				func(ctx context.Context, req *sdk.CallToolRequest, in TagListInput) (*sdk.CallToolResult, Items, error) {
					c := caller(req)
					page, err := core.ListTags(ctx, c, ops.TagPageQuery(in))
					if err != nil {
						return toolError(ctx, c, err), Items{}, nil
					}
					out := Items{Items: make([]map[string]any, 0, len(page.Tags))}
					for _, u := range page.Tags {
						out.Items = append(out.Items, transport.Compact(transport.TagJSON(u.Tag, u.Uses)))
					}
					if page.More {
						out.NextCursor = page.Tags[len(page.Tags)-1].Tag.Name
					}
					return nil, out, nil
				})
		},
	}
}
