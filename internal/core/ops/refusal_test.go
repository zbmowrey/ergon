package ops_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestS03_AC4_EveryOperationRefusesNoIdentityAndAMissingCapability walks the catalogue (DOD-S-20):
// for each operation, step 2 refuses a call with no identity, from an actor without the
// operation's capability, and with a token whose scopes lack it, naming the capability. The
// surfaces' refusal suites (TS-14) show each route and tool runs it.
func TestS03_AC4_EveryOperationRefusesNoIdentityAndAMissingCapability(t *testing.T) {
	ctx, h := context.Background(), harness.NewCore(t)
	for _, e := range ops.Catalogue() {
		saved, err := h.SaveActor(ctx, ownerOnUI, ops.ActorSaveInput{Actor: domain.ActorSave{
			Handle: "lacks-" + strings.NewReplacer(".", "-", "_", "-").Replace(e.Name), DisplayName: "x", Kind: domain.ActorAgent,
			AgentKind: new("test"), Capabilities: harness.Without(e.Needs, e.Also),
		}})
		if err != nil {
			t.Fatal(err)
		}
		for what, c := range map[string]domain.Caller{
			"no identity":           {ActorID: uuid.Nil, Surface: domain.SurfaceAPI},
			"an actor without it":   {ActorID: saved.Actor.ID, Surface: domain.SurfaceAPI},
			"a token's scopes lack": {ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI, Scopes: harness.Without(e.Needs, e.Also)},
		} {
			err := ops.Authorize(ctx, h.Core, c, e.Name)
			r, ok := domain.RefusalOf(err)
			if !ok || r.Code != domain.CodeForbidden || (c.ActorID != uuid.Nil && !strings.Contains(r.Detail, string(e.Needs))) {
				t.Errorf("%s with %s: %v", e.Name, what, err)
			}
		}
	}
}
