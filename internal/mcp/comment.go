package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// CommentAdded is comment_add's result (05#7): the comment, nulls left out, and its task.
type CommentAdded struct {
	Comment map[string]any `json:"comment"`
	Task    TaskRef        `json:"task"`
}

// CommentListInput is comment_list's arguments (05#7).
type CommentListInput struct {
	Task    string   `json:"task"`
	Kinds   []string `json:"kinds,omitempty"`
	Attempt string   `json:"attempt,omitempty"`
	After   string   `json:"after,omitempty"`
	Order   string   `json:"order,omitempty"`
	Limit   int      `json:"limit,omitempty"`
	Cursor  string   `json:"cursor,omitempty"`
}

// CommentPage is comment_list's answer: the comments in the order asked for, next_cursor when more follow,
// and truncated when the page ended early to stay within listBytes (05#9).
type CommentPage struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor,omitempty"`
	Truncated  bool             `json:"truncated,omitempty"`
}

func commentTools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpCommentAdd: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(bool), OpenWorldHint: closedWorld}, commentAdd(core))
		},
		ops.OpCommentEdit: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, &sdk.ToolAnnotations{DestructiveHint: new(true), IdempotentHint: true, OpenWorldHint: closedWorld}, commentEdit(core))
		},
		ops.OpCommentList: func(s *sdk.Server, e ops.Entry) {
			addTool(s, e, readOnly(), func(ctx context.Context, req *sdk.CallToolRequest, in CommentListInput) (*sdk.CallToolResult, CommentPage, error) {
				c := caller(req)
				switch {
				case in.Limit == 0:
					in.Limit = listDefault
				case in.Limit < 0 || in.Limit > listMax:
					return toolError(ctx, c, invalid("limit", domain.FieldOutOfRange, "must be from 1 to 100")), CommentPage{}, nil
				}
				after, err := transport.CommentAfter(in.After)
				if p := (*transport.ParamError)(nil); errors.As(err, &p) {
					return toolError(ctx, c, invalid(p.Name, p.Code, p.Problem)), CommentPage{}, nil
				}
				page, err := core.ListComments(ctx, c, ops.CommentList{Task: in.Task, Kinds: in.Kinds, Attempt: in.Attempt, After: after, Order: in.Order, Cursor: in.Cursor, Limit: in.Limit})
				if err != nil {
					return toolError(ctx, c, err), CommentPage{}, nil
				}
				return nil, commentPage(page), nil
			})
		},
	}
}

// commentAdd is comment_add's handler: the task, kind, body, reply_to, reason and on_behalf_of.
func commentAdd(core *ops.Core) handler[map[string]any, CommentAdded] { //nolint:dupl // comment_edit's shape over the add's types
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, CommentAdded, error) {
		c := caller(req)
		raw, key, err := rawArgs(args)
		c.IdempotencyKey = key
		task, ok := args["task"].(string)
		delete(raw, "task")
		if err == nil && !ok {
			err = invalid("task", domain.FieldRequired, "is required: the task's id or key")
		}
		var in ops.CommentAdd
		if err == nil {
			in, c.OnBehalfOf, err = transport.DecodeCommentAdd(task, raw)
		}
		var got ops.CommentAdded
		if err == nil {
			got, err = core.AddComment(ctx, c, in)
		}
		if err != nil {
			return toolError(ctx, c, err), CommentAdded{}, nil
		}
		return nil, CommentAdded{Comment: transport.Compact(transport.CommentJSON(got.Comment)), Task: refOf(got.Task)}, nil
	}
}

// commentEdit is comment_edit's handler: the comment, body, expected_version, reason and
// on_behalf_of as REST reads them.
func commentEdit(core *ops.Core) handler[map[string]any, CommentAdded] { //nolint:dupl // comment_add's shape over the edit's types
	return func(ctx context.Context, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, CommentAdded, error) {
		c := caller(req)
		raw, key, err := rawArgs(args)
		c.IdempotencyKey = key
		comment, ok := args["comment"].(string)
		delete(raw, "comment")
		if err == nil && !ok {
			err = invalid("comment", domain.FieldRequired, "is required: the comment's id")
		}
		var in ops.CommentEdit
		if err == nil {
			in, c.OnBehalfOf, err = transport.DecodeCommentEdit(comment, raw)
		}
		var got ops.CommentEdited
		if err == nil {
			got, err = core.EditComment(ctx, c, in)
		}
		if err != nil {
			return toolError(ctx, c, err), CommentAdded{}, nil
		}
		return nil, CommentAdded{Comment: transport.Compact(transport.CommentJSON(got.Comment)), Task: refOf(got.Task)}, nil
	}
}

// commentPage is the page's comments, nulls left out, ended early once the next would pass
// listBytes; a body over listBytes is cut to it (05#9).
func commentPage(p ops.CommentPage) CommentPage {
	out := CommentPage{Items: make([]map[string]any, 0, len(p.Comments))}
	size := 0
	for i, cm := range p.Comments {
		if len(cm.Body) > listBytes {
			cut := cm.Body[:listBytes]
			for !utf8.ValidString(cut) {
				cut = cut[:len(cut)-1]
			}
			cm.Body = cut
		}
		row := transport.Compact(transport.CommentJSON(cm))
		b, _ := json.Marshal(row) //nolint:errchkjson // a comment's JSON always encodes
		if i > 0 && size+len(b) > listBytes {
			out.Truncated = true
			break
		}
		size += len(b)
		out.Items = append(out.Items, row)
	}
	if out.Truncated || p.More {
		out.NextCursor = p.Comments[len(out.Items)-1].ID.String()
	}
	return out
}
