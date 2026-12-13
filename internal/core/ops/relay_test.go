package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestS03_AC3_RecordingTheOwnersWordsNeedsRelayAndNamesTheOwner: an agent records the owner's
// words on_behalf_of the owner only with relay, and the event names both (A-3, OP-8). No shipped
// operation lists relay yet, so the rule runs on a test operation that does (decision W2-14f).
func TestS03_AC3_RecordingTheOwnersWordsNeedsRelayAndNamesTheOwner(t *testing.T) {
	ops.WithRelayOp(t)
	ctx, h := context.Background(), harness.NewCore(t)
	saved, err := h.SaveActor(ctx, ownerOnUI, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "conductor", DisplayName: "Conductor", Kind: domain.ActorAgent, AgentKind: new("claude-code"),
		Capabilities: []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapRelay},
	}})
	if err != nil {
		t.Fatal(err)
	}
	conductor := domain.Caller{ActorID: saved.Actor.ID, Surface: domain.SurfaceMCP, OnBehalfOf: domain.OwnerHandle}
	before, _ := h.Store.HighWaterSeq(ctx)
	worker := conductor
	worker.ActorID = harness.Agent(1).ID
	scoped := conductor
	scoped.Scopes = []domain.Capability{domain.CapRead, domain.CapProduce}
	itself := conductor
	itself.OnBehalfOf = ""
	other := conductor
	other.OnBehalfOf = harness.Agent(2).Handle
	for _, c := range []struct {
		what   string
		caller domain.Caller
		code   domain.Code
	}{
		{"an agent without relay", worker, domain.CodeForbidden},
		{"a token without the relay scope", scoped, domain.CodeForbidden},
		{"in its own name, without admin", itself, domain.CodeForbidden},
		{"on behalf of another agent", other, domain.CodeValidationFailed},
	} {
		if rerr := ops.Relay(ctx, h.Core, c.caller, "Ship it."); codeOf(rerr) != c.code {
			t.Errorf("%s: want %s, got %v", c.what, c.code, rerr)
		}
	}
	if _, cerr := h.CreateTask(ctx, conductor, ops.TaskInput{Fields: domain.Input{"title": "x"}}); codeOf(cerr) != domain.CodeValidationFailed {
		t.Errorf("on_behalf_of on task.create, which does not list relay: %v", cerr)
	}
	if after, _ := h.Store.HighWaterSeq(ctx); after != before {
		t.Fatalf("refused relays wrote %d events", after-before)
	}
	if rerr := ops.Relay(ctx, h.Core, conductor, "Ship it."); rerr != nil {
		t.Fatalf("relayed with relay: %v", rerr)
	}
	events, err := h.Store.Events(ctx, ops.EventQuery{After: before, Through: before + 1, Limit: 1})
	if err != nil || len(events) != 1 || events[0].Actor != saved.Actor.ID || events[0].OnBehalfOf == nil || *events[0].OnBehalfOf != domain.OwnerActorID() {
		t.Errorf("the relayed event: %+v %v; want the conductor acting on behalf of the owner", events, err)
	}
}
