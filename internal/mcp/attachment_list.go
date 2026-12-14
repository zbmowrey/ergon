package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// AttachmentListInput is attachment_list's arguments (05#7).
type AttachmentListInput struct {
	Task           string `json:"task"`
	Kind           string `json:"kind,omitempty"`
	Role           string `json:"role,omitempty"`
	IncludeRemoved bool   `json:"include_removed,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Cursor         string `json:"cursor,omitempty"`
}

// AttachmentPage is attachment_list's answer: the attachments, oldest first, next_cursor when
// more follow, and truncated when the page ended early to stay within listBytes (05#9).
type AttachmentPage struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"next_cursor,omitempty"`
	Truncated  bool             `json:"truncated,omitempty"`
}

// attachmentList is attachment_list's handler.
func attachmentList(core *ops.Core) handler[AttachmentListInput, AttachmentPage] {
	return func(ctx context.Context, req *sdk.CallToolRequest, in AttachmentListInput) (*sdk.CallToolResult, AttachmentPage, error) {
		c := caller(req)
		switch {
		case in.Limit == 0:
			in.Limit = listDefault
		case in.Limit < 0 || in.Limit > listMax:
			return toolError(ctx, c, invalid("limit", domain.FieldOutOfRange, "must be from 1 to 100")), AttachmentPage{}, nil
		}
		q := ops.AttachmentList{Task: in.Task, Removed: in.IncludeRemoved, Cursor: in.Cursor, Limit: in.Limit}
		if in.Kind != "" {
			q.Kind = &in.Kind
		}
		if in.Role != "" {
			q.Role = &in.Role
		}
		page, err := core.ListAttachments(ctx, c, q)
		if err != nil {
			return toolError(ctx, c, err), AttachmentPage{}, nil
		}
		return nil, attachmentPage(page), nil
	}
}

// attachmentPage is the page within listBytes, a description over it left out (05#9).
func attachmentPage(p ops.AttachmentPage) AttachmentPage {
	out := AttachmentPage{Items: make([]map[string]any, 0, len(p.Attachments))}
	size := 0
	for i, a := range p.Attachments {
		if a.Description != nil && len(*a.Description) > listBytes {
			a.Description = nil
		}
		row := transport.Compact(transport.AttachmentJSON(a))
		b, _ := json.Marshal(row) //nolint:errchkjson // an attachment's JSON always encodes
		if i > 0 && size+len(b) > listBytes {
			out.Truncated = true
			break
		}
		size += len(b)
		out.Items = append(out.Items, row)
	}
	if out.Truncated || p.More {
		out.NextCursor = p.Attachments[len(out.Items)-1].ID.String()
	}
	return out
}
