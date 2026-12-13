package mcp

import (
	"context"
	"strconv"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskHistoryInput is task_history's arguments.
type TaskHistoryInput struct {
	Task     string `json:"task" jsonschema:"the task's id or key"`
	AfterSeq int64  `json:"after_seq,omitempty" jsonschema:"return the events after this seq"`
	Limit    int    `json:"limit,omitempty" jsonschema:"1 to 200, default 50"`
	Cursor   string `json:"cursor,omitempty" jsonschema:"next_cursor of the page before"`
}

// EventListInput is event_list's arguments.
type EventListInput struct {
	AfterSeq int64          `json:"after_seq" jsonschema:"return the events after this seq"`
	Task     *string        `json:"task,omitempty" jsonschema:"only this task's events, by id or key"`
	Action   *string        `json:"action,omitempty" jsonschema:"only events of this operation, such as task.create"`
	Entity   *domain.Entity `json:"entity,omitempty" jsonschema:"only events about this kind of row"`
	Limit    int            `json:"limit,omitempty" jsonschema:"1 to 200, default 50"`
	Cursor   string         `json:"cursor,omitempty" jsonschema:"next_cursor of the page before"`
}

// EventPage is a page of events (05#6 Page): next_cursor is absent on the last page.
type EventPage struct {
	Items        []map[string]any `json:"items"`
	NextCursor   string           `json:"next_cursor,omitempty"`
	HighWaterSeq *int64           `json:"high_water_seq,omitempty"`
}

func eventTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	read := &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: closedWorld}
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpTaskHistory: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{Name: ToolName(e.Name), Description: e.Summary, Annotations: read},
				func(ctx context.Context, req *sdk.CallToolRequest, in TaskHistoryInput) (*sdk.CallToolResult, EventPage, error) {
					c := caller(req)
					page, err := pageOf(in.AfterSeq, in.Cursor, in.Limit)
					if err != nil {
						return toolError(ctx, c, err), EventPage{}, nil
					}
					p, err := core.TaskHistory(ctx, c, in.Task, page)
					if err != nil {
						return toolError(ctx, c, err), EventPage{}, nil
					}
					return nil, eventPage(p, false), nil
				})
		},
		ops.OpEventList: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{Name: ToolName(e.Name), Description: e.Summary, Annotations: read},
				func(ctx context.Context, req *sdk.CallToolRequest, in EventListInput) (*sdk.CallToolResult, EventPage, error) {
					c := caller(req)
					page, err := pageOf(in.AfterSeq, in.Cursor, in.Limit)
					if err != nil {
						return toolError(ctx, c, err), EventPage{}, nil
					}
					p, err := core.ListEvents(ctx, c, ops.EventFilter{Page: page, Task: in.Task, Action: in.Action, Entity: in.Entity})
					if err != nil {
						return toolError(ctx, c, err), EventPage{}, nil
					}
					return nil, eventPage(p, true), nil
				})
		},
	}
}

// pageOf is the page asked for: after the cursor when one is given, else after after_seq.
func pageOf(after int64, cursor string, limit int) (ops.Page, error) {
	if cursor != "" {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil {
			return ops.Page{}, invalid("cursor", domain.FieldMalformed, "is not a cursor this tool gave")
		}
		after = n
	}
	return ops.Page{After: after, Limit: limit}, nil
}

func eventPage(p ops.EventPage, highWater bool) EventPage {
	out := EventPage{Items: make([]map[string]any, 0, len(p.Events))}
	for _, e := range p.Events {
		out.Items = append(out.Items, transport.Compact(transport.EventJSON(e)))
	}
	if p.More {
		out.NextCursor = strconv.FormatInt(p.Events[len(p.Events)-1].Seq, 10)
	}
	if highWater {
		out.HighWaterSeq = &p.HighWaterSeq
	}
	return out
}
