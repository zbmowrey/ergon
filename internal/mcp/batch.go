package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// BatchRef is one task task_create_batch filed: its local name and its TaskRef (05#7.1).
type BatchRef struct {
	LocalName string  `json:"local_name"`
	Task      TaskRef `json:"task"`
}

// TaskBatchCreated is task_create_batch's result: every item, in input order. All or none.
type TaskBatchCreated struct {
	Created []BatchRef `json:"created"`
}

// taskCreateBatch is task_create_batch's handler: the same body as REST's (decision W3-07a).
func taskCreateBatch(core *ops.Core) handler[map[string]any, TaskBatchCreated] {
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, TaskBatchCreated, error) {
		c := caller(req)
		raw, key, err := rawArgs(args)
		if key != "" {
			c.IdempotencyKey = key
		}
		var in ops.TaskBatch
		if err == nil {
			keepItemsCustom(raw, req.Params.Arguments)
			in, err = transport.DecodeTaskBatch(raw)
		}
		if err != nil {
			return toolError(ctx, c, err), TaskBatchCreated{}, nil
		}
		created, err := core.CreateTaskBatch(ctx, c, in)
		if err != nil {
			return toolError(ctx, c, err), TaskBatchCreated{}, nil
		}
		out := TaskBatchCreated{Created: make([]BatchRef, 0, len(created))}
		for _, b := range created {
			out.Created = append(out.Created, BatchRef{LocalName: b.LocalName, Task: refOf(*b.Task)})
		}
		return nil, out, nil
	}
}

// keepItemsCustom is keepCustom for each item of a batch. Items it cannot read are left to the
// decoder, which names what is wrong with them.
func keepItemsCustom(raw map[string]json.RawMessage, arguments json.RawMessage) {
	var written struct {
		Items []json.RawMessage `json:"items"`
	}
	var items []map[string]json.RawMessage
	if json.Unmarshal(arguments, &written) != nil || json.Unmarshal(raw[domain.BatchItems], &items) != nil || len(items) != len(written.Items) {
		return
	}
	for i, item := range items {
		keepCustom(item, written.Items[i])
	}
	if b, err := json.Marshal(items); err == nil {
		raw[domain.BatchItems] = b
	}
}
