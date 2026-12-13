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
