package rest

import (
	"net/http"
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// attachmentList is GET /tasks/{task}/attachments (04#7): a page, oldest first, as {items, next_cursor}.
func (a *api) attachmentList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := ops.AttachmentList{Task: r.PathValue("task"), Cursor: q.Get("cursor")}
	if q.Has("kind") {
		in.Kind = new(q.Get("kind"))
	}
	if q.Has("role") {
		in.Role = new(q.Get("role"))
	}
	if s := q.Get("include_removed"); s != "" {
		b, err := strconv.ParseBool(s)
		if err != nil {
			badParameter(w, r, "include_removed", domain.FieldWrongType, "include_removed must be true or false.")
			return
		}
		in.Removed = b
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			badParameter(w, r, "limit", domain.FieldWrongType, "limit must be a whole number.")
			return
		}
		in.Limit = n
	}
	page, err := a.core.ListAttachments(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(page.Attachments))
	for _, at := range page.Attachments {
		items = append(items, transport.AttachmentJSON(at))
	}
	var next any
	if page.More {
		next = page.Attachments[len(page.Attachments)-1].ID.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items, keyNextCursor: next})
}
