package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// AttemptGetInput is attempt_get's arguments (05#7).
type AttemptGetInput struct {
	Attempt string `json:"attempt"`
}

// AttemptListInput is attempt_list's arguments (05#7, FX-25): a list where REST repeats a parameter.
type AttemptListInput struct {
	Task       []string `json:"task,omitempty"`
	Holder     []string `json:"holder,omitempty"`
	ClaimedBy  []string `json:"claimed_by,omitempty"`
	Lane       []string `json:"lane,omitempty"`
	State      []string `json:"state,omitempty"`
	Outcome    []string `json:"outcome,omitempty"`
	LeaseState []string `json:"lease_state,omitempty"`
	Order      string   `json:"order,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	Cursor     string   `json:"cursor,omitempty"`
}

// AttemptPage is attempt_list's answer: the attempts, next_cursor when more follow, and truncated
// when the page ended early to stay within listBytes (05#9).
type AttemptPage struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor,omitempty"`
	Truncated  bool             `json:"truncated,omitempty"`
}

// attemptList is attempt_list's handler.
func attemptList(core *ops.Core) handler[AttemptListInput, AttemptPage] {
	return func(ctx context.Context, req *sdk.CallToolRequest, in AttemptListInput) (*sdk.CallToolResult, AttemptPage, error) {
		c := caller(req)
		switch {
		case in.Limit == 0:
			in.Limit = listDefault
		case in.Limit < 0 || in.Limit > listMax:
			return toolError(ctx, c, invalid("limit", domain.FieldOutOfRange, "must be from 1 to 100")), AttemptPage{}, nil
		}
		page, err := core.ListAttempts(ctx, c, ops.AttemptList{
			Tasks: in.Task, Holders: in.Holder, ClaimedBy: in.ClaimedBy, Lanes: in.Lane, States: in.State, Outcomes: in.Outcome,
			LeaseStates: in.LeaseState, Order: in.Order, Cursor: in.Cursor, Limit: in.Limit,
		})
		if err != nil {
			return toolError(ctx, c, err), AttemptPage{}, nil
		}
		return nil, attemptPage(page), nil
	}
}

// attemptPage is the page within listBytes (05#9).
func attemptPage(p ops.AttemptPage) AttemptPage {
	out := AttemptPage{Items: make([]map[string]any, 0, len(p.Attempts))}
	size := 0
	for i, a := range p.Attempts {
		row := transport.Compact(transport.AttemptJSON(a))
		b, _ := json.Marshal(row) //nolint:errchkjson // an attempt's JSON always encodes
		if i > 0 && size+len(b) > listBytes {
			out.Truncated = true
			break
		}
		size += len(b)
		out.Items = append(out.Items, row)
	}
	if out.Truncated || p.More {
		out.NextCursor = p.Attempts[len(out.Items)-1].Attempt.ID.String()
	}
	return out
}
