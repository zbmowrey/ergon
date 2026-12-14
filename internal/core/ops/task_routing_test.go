package ops_test

import (
	"context"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestAGuardedLaneTakesAnExistingTaskOnlyWithTheOwnersConsent is rule LN-3 at the core: filing
// straight into a guarded lane is allowed; moving an existing task there needs admin or relay
// on_behalf_of the owner, and the relayed event names the owner (W2-34).
func TestAGuardedLaneTakesAnExistingTaskOnlyWithTheOwnersConsent(t *testing.T) {
	ctx := context.Background()
	h, relayed := guardedLanes(t)
	if _, err := create(t, h, "", domain.Input{"title": "Straight in", "lane": "fable"}); err != nil {
		t.Fatalf("filing into a guarded lane: %v", err)
	}
	task, _ := create(t, h, "", domain.Input{"title": "Move me", "lane": "opus"})
	before := highWater(t, h)
	_, err := update(h, filer, task.Key, 1, domain.Input{"lane": "fable"})
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeForbidden || r.Capability != domain.CapRelay || highWater(t, h) != before {
		t.Fatalf("a producer moving a task into fable: %v; want forbidden naming relay, nothing written", err)
	}
	got, err := update(h, relayed, task.Key, 1, domain.Input{"lane": "fable"})
	if err != nil || *got.Task.Lane != "fable" {
		t.Fatalf("relayed on_behalf_of the owner: %+v, %v", got, err)
	}
	events, _ := h.Store.Events(ctx, ops.EventQuery{After: before, Through: highWater(t, h), Limit: 1})
	if len(events) != 1 || events[0].OnBehalfOf == nil || *events[0].OnBehalfOf != domain.OwnerActorID() {
		t.Errorf("the move's event %+v; want it on behalf of the owner", events)
	}
	if _, err = update(h, filer, task.Key, 2, domain.Input{"lane": "opus"}); err != nil {
		t.Fatalf("moving out of a guarded lane: %v", err)
	}
	if _, err = update(h, ownerCaller, task.Key, 3, domain.Input{"lane": "fable"}); err != nil {
		t.Fatalf("the owner (admin) moving it back: %v", err)
	}
	if _, err = update(h, filer, task.Key, 4, domain.Input{"lane": "fable", "title": "Still in fable"}); err != nil {
		t.Errorf("a producer editing a task already in fable: %v", err)
	}
}

// guardedLanes is a core with lanes fable (guarded) and opus, and a caller relaying for the owner.
func guardedLanes(t *testing.T) (harness.Core, domain.Caller) {
	ctx, h := context.Background(), harness.NewCore(t)
	for _, l := range []domain.LaneSave{{Key: "fable", Name: "Fable", Guarded: true}, {Key: "opus", Name: "Opus"}} {
		if _, err := h.SaveLane(ctx, ownerCaller, ops.LaneSaveInput{Lane: l}); err != nil {
			t.Fatal(err)
		}
	}
	relay := harness.Agent(5)
	relay.Handle, relay.Capabilities = "relay-agent", append(relay.Capabilities, domain.CapRelay)
	if err := h.Store.PutActor(ctx, relay); err != nil {
		t.Fatal(err)
	}
	return h, domain.Caller{ActorID: relay.ID, Surface: domain.SurfaceMCP, OnBehalfOf: domain.OwnerHandle}
}

// TestRoutingRefusalsListTheKnownValues is P-16 criterion 2 at the core: an unknown lane or agent
// kind is refused with the lanes that take tasks, or the kinds the enabled agents have (W2-34a).
func TestRoutingRefusalsListTheKnownValues(t *testing.T) {
	h := harness.NewCore(t)
	if _, err := h.SaveLane(context.Background(), ownerCaller, ops.LaneSaveInput{Lane: domain.LaneSave{Key: "opus", Name: "Opus"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := create(t, h, "", domain.Input{"title": "Kind", "agent_kind": "test"}); err != nil {
		t.Fatalf("a kind the harness agents have: %v", err)
	}
	task, _ := create(t, h, "", domain.Input{"title": "Other"})
	for _, c := range []struct {
		field, value, lists string
	}{
		{"lane", "nope", "one of any, opus"},
		{"agent_kind", "codex", "one of ergon-smoke, test"},
	} {
		_, cerr := create(t, h, "", domain.Input{"title": "x", c.field: c.value})
		_, uerr := update(h, filer, task.Key, 1, domain.Input{c.field: c.value})
		for _, err := range []error{cerr, uerr} {
			r, ok := domain.RefusalOf(err)
			if !ok || r.Code != domain.CodeValidationFailed || len(r.Fields) != 1 || r.Fields[0].Field != c.field || !strings.Contains(r.Fields[0].Problem, c.lists) {
				t.Errorf("%s %q: %+v; want validation_failed on %s listing %q", c.field, c.value, r, c.field, c.lists)
			}
		}
	}
}
