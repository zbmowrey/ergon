package ops_test

import (
	"context"
	"reflect"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// setupCaller is the owner (admin), an agent without admin, or no actor. The model's actor writes
// (TS-2) touch only handles no other action calls as.
func setupCaller(rt *rapid.T) domain.Caller {
	id := rapid.SampledFrom([]uuid.UUID{domain.OwnerActorID(), domain.OwnerActorID(), actorA, uuid.Nil}).Draw(rt, "set-up caller")
	return domain.Caller{ActorID: id, Surface: domain.SurfaceAPI, RequestID: "r"}
}

func (m *model) actorSave(rt *rapid.T) {
	c := setupCaller(rt)
	in := ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle:       rapid.SampledFrom([]string{"worker-1", "worker-2", domain.OwnerHandle, domain.SystemHandle, "Bad Handle"}).Draw(rt, "handle"),
		DisplayName:  rapid.SampledFrom([]string{"Worker", "Worker one", " "}).Draw(rt, "display name"),
		Kind:         rapid.SampledFrom([]domain.ActorKind{domain.ActorAgent, domain.ActorAgent, domain.ActorHuman}).Draw(rt, "kind"),
		AgentKind:    rapid.SampledFrom([]*string{new("claude-code"), new("codex"), nil}).Draw(rt, "agent kind"),
		Capabilities: rapid.SliceOfDistinct(rapid.SampledFrom(domain.AllCapabilities()), func(c domain.Capability) domain.Capability { return c }).Draw(rt, "capabilities"),
	}}
	known := m.actorsKnown(rt)
	before := m.written()
	got, err := m.h.SaveActor(context.Background(), c, in)
	code := m.admits(rt, c, domain.CapAdmin)
	if code == "" {
		code = codeOf(domain.CheckActorSave(in.Actor))
	}
	var want domain.Actor
	var prev *domain.Actor
	if code == "" {
		if a, ok := known[in.Actor.Handle]; ok {
			prev = &a
		}
		var refusal error
		want, refusal = domain.SaveActor(prev, in.Actor, got.Actor.ID, m.h.Clock.Now())
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "actor.save", err, code)
		m.nothingWritten(rt, before, "a refused actor.save")
	case err != nil || !reflect.DeepEqual(got.Actor, want) || got.Created != (prev == nil):
		rt.Fatalf("actor.save answered %+v (error %v); want %+v", got, err, want)
	case len(domain.ActorChanges(prev, want)) == 0:
		m.nothingWritten(rt, before, "an actor.save that changes nothing")
	default:
		m.oneEvent(rt, before, ops.OpActorSave, domain.EntityActor)
		known[want.Handle] = want
	}
}

func (m *model) actorDisable(rt *rapid.T) {
	c := setupCaller(rt)
	handle := rapid.SampledFrom([]string{"worker-1", "worker-2", domain.OwnerHandle, domain.SystemHandle, "nobody"}).Draw(rt, "handle")
	known := m.actorsKnown(rt)
	before := m.written()
	got, err := m.h.DisableActor(context.Background(), c, ops.ActorDisableInput{Handle: handle})
	code := m.admits(rt, c, domain.CapAdmin)
	prev, ok := known[handle]
	if code == "" && !ok {
		code = domain.CodeNotFound
	}
	var want domain.Actor
	var changed bool
	if code == "" {
		var refusal error
		want, changed, refusal = domain.DisableActor(prev, m.h.Clock.Now())
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "actor.disable", err, code)
		m.nothingWritten(rt, before, "a refused actor.disable")
	case err != nil || !reflect.DeepEqual(got, want):
		rt.Fatalf("actor.disable %s answered %+v (error %v); want %+v", handle, got, err, want)
	case !changed:
		m.nothingWritten(rt, before, "disabling a disabled actor")
	default:
		m.oneEvent(rt, before, ops.OpActorDisable, domain.EntityActor)
		known[handle] = want
	}
}

// holdAdmits is the refusal step 2 gives c for actor.hold and actor.unhold: dispatch or admin.
func (m *model) holdAdmits(rt *rapid.T, c domain.Caller) domain.Code {
	if m.admits(rt, c, domain.CapDispatch) == "" || m.admits(rt, c, domain.CapAdmin) == "" {
		return ""
	}
	return domain.CodeForbidden
}

// actorHold is actor.hold (C-18): a hold with a reason, on an agent; a second hold with the same
// reason changes nothing (E-2).
func (m *model) actorHold(rt *rapid.T) {
	c := setupCaller(rt)
	handle := rapid.SampledFrom([]string{"worker-1", "worker-2", domain.OwnerHandle, domain.SystemHandle, "nobody"}).Draw(rt, "handle")
	reason := rapid.SampledFrom([]*string{nil, new("lunch"), new("lunch"), new("a call")}).Draw(rt, "reason")
	known := m.actorsKnown(rt)
	before := m.written()
	got, err := m.h.HoldActor(context.Background(), c, ops.ActorHoldInput{Handle: handle, Reason: reason})
	code := m.holdAdmits(rt, c)
	prev, ok := known[handle]
	switch {
	case code != "":
	case reason == nil:
		code = domain.CodeValidationFailed
	case !ok:
		code = domain.CodeNotFound
	}
	var want domain.Actor
	var changed bool
	if code == "" {
		var refusal error
		want, changed, refusal = domain.HoldActor(prev, c.ActorID, *reason, m.h.Clock.Now())
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "actor.hold", err, code)
		m.nothingWritten(rt, before, "a refused actor.hold")
	case err != nil || !reflect.DeepEqual(got, want):
		rt.Fatalf("actor.hold %s answered %+v (error %v); want %+v", handle, got, err, want)
	case !changed:
		m.nothingWritten(rt, before, "holding a worker for the reason it is held")
	default:
		m.oneEvent(rt, before, ops.OpActorHold, domain.EntityActor)
		known[handle] = want
	}
}

// actorUnhold is actor.unhold: the hold goes; an actor not held stays as it was (E-2).
func (m *model) actorUnhold(rt *rapid.T) {
	c := setupCaller(rt)
	handle := rapid.SampledFrom([]string{"worker-1", "worker-2", domain.OwnerHandle, "nobody"}).Draw(rt, "handle")
	known := m.actorsKnown(rt)
	before := m.written()
	got, err := m.h.UnholdActor(context.Background(), c, ops.ActorHoldInput{Handle: handle})
	code := m.holdAdmits(rt, c)
	prev, ok := known[handle]
	if code == "" && !ok {
		code = domain.CodeNotFound
	}
	want, changed := domain.UnholdActor(prev)
	switch {
	case code != "":
		refusedWith(rt, "actor.unhold", err, code)
		m.nothingWritten(rt, before, "a refused actor.unhold")
	case err != nil || !reflect.DeepEqual(got, want):
		rt.Fatalf("actor.unhold %s answered %+v (error %v); want %+v", handle, got, err, want)
	case !changed:
		m.nothingWritten(rt, before, "unholding a worker not held")
	default:
		m.oneEvent(rt, before, ops.OpActorUnhold, domain.EntityActor)
		known[handle] = want
	}
}

// oneEvent holds an accepted set-up write to exactly one event and one signal, about no task.
func (m *model) oneEvent(rt *rapid.T, before written, action string, entity domain.Entity) {
	after := m.written()
	if after.events != before.events+1 || after.signals != before.signals+1 || after.tasks != before.tasks {
		rt.Fatalf("%s wrote %d events and %d signals for one change; want exactly one of each", action,
			after.events-before.events, after.signals-before.signals)
	}
	m.events = append(m.events, modelEvent{action: action, entity: entity})
}

func codeOf(err error) domain.Code {
	if r, ok := domain.RefusalOf(err); ok {
		return r.Code
	}
	return ""
}
