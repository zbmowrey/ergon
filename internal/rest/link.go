package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// linkAdd is POST /links: from, to, kind, note and reason. It answers 201 with the link.
func (a *api) linkAdd(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if !readJSON(w, r, &body) {
		return
	}
	in, reason, err := transport.DecodeLinkAdd(body)
	if err != nil {
		fail(w, r, err)
		return
	}
	got, err := a.core.AddLink(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.LinkAdd{Link: in, Reason: reason})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, transport.LinkJSON(got.Link, got.From, got.To))
}

// linkRemove is DELETE /links/{link}: the row goes (LK-4), so the reason, if any, is the query
// parameter reason (04#6.1). It answers 200 with the link as it was.
func (a *api) linkRemove(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := ops.LinkRemove{Link: r.PathValue("link")}
	for name := range q {
		if name != "reason" {
			badParameter(w, r, name, domain.FieldUnknown, "link.remove takes only reason as a query parameter.")
			return
		}
		reason := q.Get(name)
		in.Reason = &reason
	}
	got, err := a.core.RemoveLink(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.LinkJSON(got.Link, got.From, got.To))
}
