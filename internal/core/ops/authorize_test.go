package ops_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// Step 2 of the pipeline (02#3): the caller's actor must exist, not be disabled and hold the
// capability the catalogue names; the refusal names it, and nothing is written.

func TestEveryOperationNamesTheCapabilityItNeeds(t *testing.T) {
	for _, e := range ops.Catalogue() {
		if !slices.Contains(domain.AllCapabilities(), e.Needs) {
			t.Errorf("%s needs %q, which is not a capability", e.Name, e.Needs)
		}
	}
}

func TestAuthorizeRefusesUnknownDisabledAndUncapableActors(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	reader := harness.Agent(5)
	reader.Capabilities = []domain.Capability{domain.CapRead}
	gone := harness.Agent(6)
	gone.DisabledAt = new(harness.Epoch)
	for _, a := range []domain.Actor{reader, gone} {
		if err := h.Store.PutActor(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	in := ops.TaskInput{Fields: domain.Input{"title": "x"}}
	for name, c := range map[string]struct {
		caller domain.Caller
		detail string
	}{
		"unknown":  {domain.Caller{ActorID: harness.CountingID(999)}, "task.create needs a known actor"},
		"disabled": {domain.Caller{ActorID: gone.ID}, "actor agent-6 is disabled"},
		"no cap":   {domain.Caller{ActorID: reader.ID}, "task.create needs the produce capability"},
	} {
		_, err := h.CreateTask(ctx, c.caller, in)
		var r *domain.RefusalError
		if !errors.As(err, &r) || r.Code != domain.CodeForbidden || r.Detail != c.detail {
			t.Errorf("%s: want forbidden %q, got %v", name, c.detail, err)
		}
	}
	if _, err := h.GetTask(ctx, domain.Caller{ActorID: gone.ID}, "ERG-1"); !isCode(err, domain.CodeForbidden) {
		t.Errorf("a read by a disabled actor: %v", err)
	}
	if _, err := h.GetTask(ctx, domain.Caller{ActorID: reader.ID}, "ERG-1"); !isCode(err, domain.CodeNotFound) {
		t.Errorf("a read by a reader passes step 2: %v", err)
	}
	if n, _ := h.Store.HighWaterSeq(ctx); n != 0 {
		t.Errorf("a refused call wrote %d events", n)
	}
}

func TestTheSessionContextGoesOnTheEventAsStated(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	c := domain.Caller{ActorID: harness.Agent(1).ID, Surface: domain.SurfaceMCP, SessionRef: "s-2", WorkerLabel: "beta"}
	if _, err := h.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "x"}}); err != nil {
		t.Fatal(err)
	}
	page, err := h.ListEvents(ctx, c, ops.EventFilter{})
	if err != nil || len(page.Events) != 1 {
		t.Fatalf("events: %+v %v", page, err)
	}
	e := page.Events[0]
	if e.SessionRef == nil || *e.SessionRef != "s-2" || e.WorkerLabel == nil || *e.WorkerLabel != "beta" || e.Actor != c.ActorID {
		t.Errorf("event: actor %s session %v worker %v", e.Actor, e.SessionRef, e.WorkerLabel)
	}
	for _, bad := range []domain.Caller{
		{ActorID: c.ActorID, SessionRef: strings.Repeat("s", domain.SessionMax+1)},
		{ActorID: c.ActorID, WorkerLabel: "two\nlines"},
	} {
		if _, err := h.CreateTask(ctx, bad, ops.TaskInput{Fields: domain.Input{"title": "x"}}); !isCode(err, domain.CodeValidationFailed) {
			t.Errorf("session %q worker %q: %v", bad.SessionRef, bad.WorkerLabel, err)
		}
	}
}

func isCode(err error, code domain.Code) bool {
	r, ok := domain.RefusalOf(err)
	return ok && r.Code == code
}
