package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TagListInput is tag_list's arguments.
type TagListInput struct {
	Limit  int    `json:"limit,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}

func tagTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTagList: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(),
				func(ctx context.Context, req *sdk.CallToolRequest, in TagListInput) (*sdk.CallToolResult, Items, error) {
					c := caller(req)
					page, err := core.ListTags(ctx, c, ops.TagPageQuery{After: in.Cursor, Limit: in.Limit})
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
