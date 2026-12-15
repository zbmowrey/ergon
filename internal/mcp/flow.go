package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// flowDefault is flow_summary's attention rows unless more are asked for (05#9: 20, at most 50).
const flowDefault = 20

// flowTools is flow_summary, read as REST reads its query, so both surfaces answer one summary.
func flowTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpFlowSummary: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, args transport.FlowArgs) (*sdk.CallToolResult, map[string]any, error) {
				c := caller(req)
				if args.Limit == 0 {
					args.Limit = flowDefault
				}
				in, perr := transport.FlowQueryOf(args)
				var got ops.FlowSummary
				var err error = perr
				if perr == nil {
					got, err = core.SummarizeFlow(ctx, c, in)
				}
				if err != nil {
					return toolError(ctx, c, err), nil, nil
				}
				return nil, transport.FlowJSON(got), nil
			})
		},
	}
}
