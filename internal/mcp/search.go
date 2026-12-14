package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskSearchInput is task_search's arguments (05#8): q and task_list's filters; the contract
// refuses task_list's order, fields and cursor (decision W3-06c).
type TaskSearchInput struct {
	Q string `json:"q"`
	TaskListInput
}

// TaskSearchPage is task_search's answer: the hits as rows, best first, and truncated when some
// were left out to stay within the budget.
type TaskSearchPage struct {
	Items     []map[string]any `json:"items"`
	Truncated bool             `json:"truncated"`
}

// searchBytes is a search's cap when a limit is named (05#9).
const searchBytes = 8 << 10

func searchTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskSearch: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, in TaskSearchInput) (*sdk.CallToolResult, TaskSearchPage, error) {
				c := caller(req)
				limit := in.Limit
				in.Limit = 1 // task_list's own limit rule is not search's: the core checks it
				args, err := listArgs(in.TaskListInput)
				var hits []domain.SearchHit
				if err == nil {
					hits, err = core.SearchTasks(ctx, c, ops.TaskSearch{Phrase: in.Q, Filter: args.Query.Filter, Parent: args.Parent, CreatedBy: args.CreatedBy, Limit: limit})
				}
				if err != nil {
					return toolError(ctx, c, err), TaskSearchPage{}, nil
				}
				budget := transport.SearchBudget
				if limit != 0 {
					budget = searchBytes
				}
				items, truncated := transport.SearchRows(hits, budget)
				return nil, TaskSearchPage{Items: items, Truncated: truncated}, nil
			})
		},
	}
}
