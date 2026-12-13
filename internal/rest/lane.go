package rest

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// laneSave is PUT /lanes/{lane} (04#6.1): an upsert keyed by the key in the path, answering 201
// with a new lane and 200 with a changed or unchanged one.
func (a *api) laneSave(w http.ResponseWriter, r *http.Request) { //nolint:dupl // actor.save is the same upsert over another row; putRow holds what they share
	putRow(w, r, func(in domain.LaneSave, reason *string) (map[string]any, bool, error) {
		in.Key = r.PathValue("lane")
		saved, err := a.core.SaveLane(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.LaneSaveInput{Lane: in, Reason: reason})
		return transport.LaneJSON(saved.Lane), saved.Created, err
	})
}

// laneArchive is POST /lanes/{lane}/archive; the body, if any, carries the reason.
func (a *api) laneArchive(w http.ResponseWriter, r *http.Request) {
	reason, ok := optionalReason(w, r)
	if !ok {
		return
	}
	l, err := a.core.ArchiveLane(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.LaneArchiveInput{Key: r.PathValue("lane"), Reason: reason})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.LaneJSON(l))
}
