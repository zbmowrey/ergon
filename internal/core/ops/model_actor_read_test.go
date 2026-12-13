package ops_test

import (
	"context"
	"reflect"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The model's actor reads (TS-2, W2-13). The model keeps every actor by handle, read from the
// store once before its first set-up step: the built-in actors and the harness's agents.

// actorsKnown is the model's actors, loaded from the store at first use.
func (m *model) actorsKnown(rt *rapid.T) map[string]domain.Actor {
	if m.actors == nil {
		all, err := m.h.Store.Actors(context.Background())
		if err != nil {
			rt.Fatalf("reading the actors: %v", err)
		}
		m.actors = map[string]domain.Actor{}
		for _, a := range all {
			m.actors[a.Handle] = a
		}
	}
	return m.actors
}

// admits is the refusal step 2 gives c for an operation that needs capability need, or "".
func (m *model) admits(rt *rapid.T, c domain.Caller, need domain.Capability) domain.Code {
	for _, a := range m.actorsKnown(rt) {
		if a.ID == c.ActorID && a.DisabledAt == nil && a.Can(need) {
			return ""
		}
	}
	return domain.CodeForbidden
}

func (m *model) actorReads(rt *rapid.T) {
	c := caller(rt)
	known := m.actorsKnown(rt)
	before := m.written()
	list, err := m.h.ListActors(context.Background(), c)
	me, meErr := m.h.Me(context.Background(), c)
	m.nothingWritten(rt, before, "actor.list and actor.me")
	if code := m.admits(rt, c, domain.CapRead); code != "" {
		refusedWith(rt, "actor.list", err, code)
		refusedWith(rt, "actor.me", meErr, code)
		return
	}
	if err != nil || len(list) != len(known) {
		rt.Fatalf("actor.list answered %d actors (error %v); the model holds %d", len(list), err, len(known))
	}
	for i, a := range list {
		if !reflect.DeepEqual(a, known[a.Handle]) || (i > 0 && list[i-1].Handle >= a.Handle) {
			rt.Fatalf("actor.list's actor %d is %+v; want %+v, by handle", i, a, known[a.Handle])
		}
		if a.ID == c.ActorID && (meErr != nil || !reflect.DeepEqual(me.Actor, a) || !reflect.DeepEqual(me.Capabilities, a.Capabilities)) {
			rt.Fatalf("actor.me answered %+v (error %v); want %+v", me, meErr, a)
		}
	}
}
