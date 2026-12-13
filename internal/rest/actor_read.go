package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// The members of a list's answer (04#7.1).
const (
	itemsKey      = "items"
	keyNextCursor = "next_cursor"
)

// actorList is GET /actors: every actor, as {items}.
func (a *api) actorList(w http.ResponseWriter, r *http.Request) {
	actors, err := a.core.ListActors(r.Context(), transport.Caller(r, domain.SurfaceAPI))
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(actors))
	for _, x := range actors {
		items = append(items, transport.ActorJSON(x))
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items})
}

// actorMe is GET /actors/me: the caller's actor, credential and effective capabilities (04#3.3).
func (a *api) actorMe(w http.ResponseWriter, r *http.Request) {
	me, err := a.core.Me(r.Context(), transport.Caller(r, domain.SurfaceAPI))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.MeJSON(me.Actor, me.Credential, me.Capabilities))
}
