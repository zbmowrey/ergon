package rest

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskHistory answers a page of one task's events in seq order (04#6.2).
func (a *api) taskHistory(w http.ResponseWriter, r *http.Request) {
	page, ok := pageOf(w, r)
	if !ok {
		return
	}
	p, err := a.core.TaskHistory(r.Context(), transport.Caller(r, domain.SurfaceAPI), r.PathValue("task"), page)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pageJSON(p, false))
}

// eventList answers the events after a seq, in seq order, with no gaps (04#7.5, S-12), and the
// high-water seq.
func (a *api) eventList(w http.ResponseWriter, r *http.Request) {
	page, ok := pageOf(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := ops.EventFilter{Page: page, Task: param(q, "task"), Action: param(q, "action")}
	if e := param(q, "entity"); e != nil {
		entity := domain.Entity(*e)
		f.Entity = &entity
	}
	p, err := a.core.ListEvents(r.Context(), transport.Caller(r, domain.SurfaceAPI), f)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, pageJSON(p, true))
}

// pageOf reads after_seq (or the cursor, which is the last seq of the page before) and limit.
// A value that is not a whole number is 400 invalid_parameter; a number out of range is the
// core's refusal.
func pageOf(w http.ResponseWriter, r *http.Request) (ops.Page, bool) {
	q := r.URL.Query()
	after := q.Get("cursor")
	if after == "" {
		after = q.Get("after_seq")
	}
	var (
		page ops.Page
		err  error
	)
	if after != "" {
		if page.After, err = strconv.ParseInt(after, 10, 64); err != nil {
			badParameter(w, r, "after_seq", domain.FieldWrongType, "after_seq and cursor must be a whole number.")
			return page, false
		}
	}
	if limit := q.Get("limit"); limit != "" {
		if page.Limit, err = strconv.Atoi(limit); err != nil {
			badParameter(w, r, "limit", domain.FieldWrongType, "limit must be a whole number.")
			return page, false
		}
	}
	return page, true
}

func param(q url.Values, name string) *string {
	if !q.Has(name) {
		return nil
	}
	v := q.Get(name)
	return &v
}

// pageJSON is a page of events (04#7.1): items, and next_cursor, the last seq returned when
// more follow and null on the last page; event.list adds high_water_seq (04#7.5).
func pageJSON(p ops.EventPage, highWater bool) map[string]any {
	items := make([]map[string]any, 0, len(p.Events))
	for _, e := range p.Events {
		items = append(items, transport.EventJSON(e))
	}
	out := map[string]any{itemsKey: items, keyNextCursor: nil}
	if p.More {
		out["next_cursor"] = strconv.FormatInt(p.Events[len(p.Events)-1].Seq, 10)
	}
	if highWater {
		out["high_water_seq"] = p.HighWaterSeq
	}
	return out
}
