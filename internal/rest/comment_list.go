package rest

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// commentList is GET /tasks/{task}/comments?kind=&attempt=&after=&order=&cursor=&limit= (04#7): a page of
// the task's comments, oldest first unless order is newest, as {items, next_cursor}. kind is any
// of, repeated or separated by commas; attempt keeps the comments written in that attempt, after
// the comments added later than that time; the cursor is the id of the page's last comment, null
// on the last page.
func (a *api) commentList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := ops.CommentList{Task: r.PathValue("task"), Attempt: q.Get("attempt"), Order: q.Get("order"), Cursor: q.Get("cursor")}
	for _, v := range q["kind"] {
		in.Kinds = append(in.Kinds, strings.Split(v, ",")...)
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			badParameter(w, r, "limit", domain.FieldWrongType, "limit must be a whole number.")
			return
		}
		in.Limit = n
	}
	after, err := transport.CommentAfter(q.Get("after"))
	if p := (*transport.ParamError)(nil); errors.As(err, &p) {
		badParameter(w, r, p.Name, p.Code, p.Name+" "+p.Problem+".")
		return
	}
	in.After = after
	page, err := a.core.ListComments(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(page.Comments))
	for _, c := range page.Comments {
		items = append(items, transport.CommentJSON(c))
	}
	var next any
	if page.More {
		next = page.Comments[len(page.Comments)-1].ID.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items, keyNextCursor: next})
}
