package ops_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestCapabilitiesAgreeWithAuthorize: for every set of an actor's capabilities and the token's
// scopes, an operation the caller's capabilities allow passes step 2 (directly, or on_behalf_of
// the owner where it lists relay), and one they do not allow is refused. So what MCP's tools/list
// shows (MCP-05) is exactly what the caller may call.
func TestCapabilitiesAgreeWithAuthorize(t *testing.T) {
	ops.WithRelayOp(t)
	ctx, h := context.Background(), harness.NewCore(t)
	all := domain.AllCapabilities()
	scopes := [][]domain.Capability{nil, {}, all}
	for _, c := range all {
		scopes = append(scopes, []domain.Capability{c}, harness.Without(c))
	}
	for mask := range uint64(1) << len(all) {
		a := actorWith(mask)
		if err := h.Store.PutActor(ctx, a); err != nil {
			t.Fatal(err)
		}
		for _, s := range scopes {
			agree(ctx, t, h, domain.Caller{ActorID: a.ID, Scopes: s})
		}
	}
	gone := harness.Agent(7)
	gone.DisabledAt = new(harness.Epoch)
	if err := h.Store.PutActor(ctx, gone); err != nil {
		t.Fatal(err)
	}
	for _, c := range []domain.Caller{{ActorID: gone.ID}, {ActorID: harness.CountingID(999)}, {}} {
		if caps, err := h.Capabilities(ctx, c); err != nil || len(caps) != 0 {
			t.Errorf("actor %s: %v %v, want no capabilities", c.ActorID, caps, err)
		}
	}
}

// actorWith is a test agent holding the capabilities whose bits are set in mask.
func actorWith(mask uint64) domain.Actor {
	a := harness.Agent(0)
	a.ID, a.Handle, a.Capabilities = harness.CountingID(5000+mask), fmt.Sprintf("caps-%d", mask), nil
	for i, c := range domain.AllCapabilities() {
		if mask&(1<<i) != 0 {
			a.Capabilities = append(a.Capabilities, c)
		}
	}
	return a
}

func agree(ctx context.Context, t *testing.T, h harness.Core, c domain.Caller) {
	t.Helper()
	caps, err := h.Capabilities(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ops.Catalogue() {
		passes := ops.Authorize(ctx, h.Core, c, e.Name) == nil
		if relayed := c; e.Relay && !passes {
			relayed.OnBehalfOf = domain.OwnerHandle
			passes = ops.Authorize(ctx, h.Core, relayed, e.Name) == nil
		}
		if e.Allows(caps) != passes {
			t.Errorf("%s by an actor with capabilities %v and scopes %v: allows %v, step 2 passes %v", e.Name, caps, c.Scopes, e.Allows(caps), passes)
		}
	}
	if c.Scopes != nil && slices.ContainsFunc(caps, func(x domain.Capability) bool { return !slices.Contains(c.Scopes, x) }) {
		t.Errorf("capabilities %v hold one the scopes %v lack", caps, c.Scopes)
	}
}
