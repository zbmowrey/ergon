package rest

import (
	"net/http"
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// tagList is GET /tags?cursor=&limit=: a page of tags by name with their use, as {items,
// next_cursor}; the cursor is the last name of the page, null on the last page.
func (a *api) tagList(w http.ResponseWriter, r *http.Request) {
	q := ops.TagPageQuery{After: r.URL.Query().Get("cursor")}
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			badParameter(w, r, "limit", domain.FieldWrongType, "limit must be a number.")
			return
		}
		q.Limit = n
	}
	page, err := a.core.ListTags(r.Context(), transport.Caller(r, domain.SurfaceAPI), q)
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(page.Tags))
	for _, u := range page.Tags {
		items = append(items, transport.TagJSON(u.Tag, u.Uses))
	}
	var next any
	if page.More {
		next = page.Tags[len(page.Tags)-1].Tag.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items, keyNextCursor: next})
}
