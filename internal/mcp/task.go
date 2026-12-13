package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskGetInput is task_get's arguments.
type TaskGetInput struct {
	Task string `json:"task" jsonschema:"the task's id or key"`
}

var closedWorld = new(bool) //nolint:gochecknoglobals // openWorldHint false on every tool (05#5.7); a pointer the SDK only reads

func taskTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskGet: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{
				Name: ToolName(e.Name), Description: e.Summary,
				Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: closedWorld},
			}, func(ctx context.Context, req *sdk.CallToolRequest, in TaskGetInput) (*sdk.CallToolResult, map[string]any, error) {
				c := caller(req)
				t, err := core.GetTask(ctx, c, in.Task)
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.Compact(transport.TaskJSON(t)), nil
			})
		},
	}
}
