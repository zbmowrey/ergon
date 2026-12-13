package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

var setUpAt = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

func TestBuiltinsHaveTheirFixedIDs(t *testing.T) {
	actors := domain.BuiltinActors(setUpAt)
	if actors[0].ID != domain.SystemActorID() || actors[0].Can(domain.CapAdmin) || !actors[0].Can(domain.CapRead) {
		t.Errorf("system: %+v", actors[0])
	}
	if owner := actors[1]; owner.ID != domain.OwnerActorID() || !owner.IsOwner || owner.Kind != domain.ActorHuman || len(owner.Capabilities) != 6 {
		t.Errorf("owner: %+v", owner)
	}
}

func agent(handle string, caps ...domain.Capability) domain.ActorSave {
	return domain.ActorSave{Handle: handle, DisplayName: "Worker", Kind: domain.ActorAgent, AgentKind: new("claude-code"), Capabilities: caps}
}

func TestCheckActorSaveRefusesEachBadField(t *testing.T) {
	cases := map[string]struct {
		change func(*domain.ActorSave)
		field  string
	}{
		"handle slug":       {func(a *domain.ActorSave) { a.Handle = "Worker 1" }, "handle"},
		"handle me":         {func(a *domain.ActorSave) { a.Handle = "me" }, "handle"},
		"display name":      {func(a *domain.ActorSave) { a.DisplayName = " " }, "display_name"},
		"display two lines": {func(a *domain.ActorSave) { a.DisplayName = "a\nb" }, "display_name"},
		"display not utf-8": {func(a *domain.ActorSave) { a.DisplayName = "\xff" }, "display_name"},
		"display too long":  {func(a *domain.ActorSave) { a.DisplayName = strings.Repeat("a", 201) }, "display_name"},
		"kind system":       {func(a *domain.ActorSave) { a.Kind = domain.ActorSystem }, "kind"},
		"kind unknown":      {func(a *domain.ActorSave) { a.Kind = "robot" }, "kind"},
		"agent no kind":     {func(a *domain.ActorSave) { a.AgentKind = nil }, "agent_kind"},
		"agent bad kind":    {func(a *domain.ActorSave) { a.AgentKind = new("Claude Code") }, "agent_kind"},
		"human agent kind":  {func(a *domain.ActorSave) { a.Kind = domain.ActorHuman }, "agent_kind"},
		"no capabilities":   {func(a *domain.ActorSave) { a.Capabilities = nil }, "capabilities"},
		"bad capability":    {func(a *domain.ActorSave) { a.Capabilities = []domain.Capability{"read", "fly"} }, "capabilities"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			in := agent("worker-1", domain.CapRead)
			c.change(&in)
			refusedOn(t, domain.CheckActorSave(in), domain.CodeValidationFailed, c.field)
		})
	}
	if err := domain.CheckActorSave(agent("worker-1")); err == nil {
		t.Error("an empty capability set that is null was accepted")
	}
	if err := domain.CheckActorSave(agent("worker-1", domain.CapRead, domain.CapConsume)); err != nil {
		t.Errorf("a good agent: %v", err)
	}
	human := domain.ActorSave{Handle: "owner", DisplayName: "Me", Kind: domain.ActorHuman, Capabilities: domain.AllCapabilities()}
	if err := domain.CheckActorSave(human); err != nil {
		t.Errorf("a good human: %v", err)
	}
	if err := domain.CheckActorSave(agent("worker-1", []domain.Capability{}...)); err != nil {
		t.Errorf("an empty capability list: %v", err)
	}
}

func TestSaveActorNewAndChanged(t *testing.T) {
	id := uuid.MustParse("00000000-0000-7000-8000-000000000009")
	a, err := domain.SaveActor(nil, agent("worker-1", domain.CapConsume, domain.CapRead, domain.CapRead), id, setUpAt)
	if err != nil || a.ID != id || !a.CreatedAt.Equal(setUpAt) || len(a.Capabilities) != 2 || a.Capabilities[0] != domain.CapRead {
		t.Fatalf("new agent: %+v %v", a, err)
	}
	in := agent("worker-1", domain.CapRead)
	in.DisplayName = "Worker one"
	b, err := domain.SaveActor(&a, in, uuid.Nil, setUpAt.Add(time.Hour))
	if err != nil || b.ID != id || !b.CreatedAt.Equal(setUpAt) || b.DisplayName != "Worker one" || b.Can(domain.CapConsume) {
		t.Fatalf("changed agent: %+v %v", b, err)
	}
}

func TestActorChanges(t *testing.T) {
	a, _ := domain.SaveActor(nil, agent("worker-1", domain.CapConsume, domain.CapRead), uuid.New(), setUpAt)
	in := agent("worker-1", domain.CapRead)
	in.DisplayName = "Worker one"
	b, _ := domain.SaveActor(&a, in, uuid.Nil, setUpAt)
	changes := domain.ActorChanges(&a, b)
	if len(changes) != 2 || changes[0].Field != "display_name" || changes[1].Field != "capabilities" {
		t.Errorf("changes: %+v", changes)
	}
	if got := domain.ActorChanges(nil, a); len(got) != 6 || string(got[0].Before) != "null" {
		t.Errorf("a new actor's changes: %+v", got)
	}
	if got := domain.ActorChanges(&b, b); got != nil {
		t.Errorf("no change, yet %+v", got)
	}
}

func TestSaveActorRefusesWhatTheModelForbids(t *testing.T) {
	builtins := domain.BuiltinActors(setUpAt)
	system, owner := builtins[0], builtins[1]
	human := domain.ActorSave{Handle: "second", DisplayName: "Second", Kind: domain.ActorHuman, Capabilities: domain.AllCapabilities()}
	_, err := domain.SaveActor(nil, human, uuid.Nil, setUpAt)
	refusedOn(t, err, domain.CodeValidationFailed, "kind")
	_, err = domain.SaveActor(&system, agent("system", domain.CapRead), uuid.Nil, setUpAt)
	refusedOn(t, err, domain.CodeValidationFailed, "handle")
	_, err = domain.SaveActor(&owner, agent("owner", domain.CapRead), uuid.Nil, setUpAt)
	refusedOn(t, err, domain.CodeValidationFailed, "kind")
	ownerIn := domain.ActorSave{Handle: "owner", DisplayName: "Zed", Kind: domain.ActorHuman, Capabilities: []domain.Capability{domain.CapRead}}
	_, err = domain.SaveActor(&owner, ownerIn, uuid.Nil, setUpAt)
	refusedOn(t, err, domain.CodeValidationFailed, "capabilities")
	ownerIn.Capabilities = domain.AllCapabilities()
	if renamed, err := domain.SaveActor(&owner, ownerIn, uuid.Nil, setUpAt); err != nil || renamed.DisplayName != "Zed" || !renamed.IsOwner {
		t.Errorf("renaming the owner: %+v %v", renamed, err)
	}
}

func TestDisableActor(t *testing.T) {
	builtins := domain.BuiltinActors(setUpAt)
	for _, a := range builtins {
		_, _, err := domain.DisableActor(a, setUpAt)
		refusedOn(t, err, domain.CodeValidationFailed, "actor")
	}
	w, _ := domain.SaveActor(nil, agent("worker-1", domain.CapRead), uuid.New(), setUpAt)
	d, changed, err := domain.DisableActor(w, setUpAt)
	if err != nil || !changed || d.DisabledAt == nil {
		t.Fatalf("disable: %+v %v %v", d, changed, err)
	}
	again, changed, err := domain.DisableActor(d, setUpAt.Add(time.Hour))
	if err != nil || changed || !again.DisabledAt.Equal(setUpAt) {
		t.Errorf("disable twice: %+v %v %v", again, changed, err)
	}
}
