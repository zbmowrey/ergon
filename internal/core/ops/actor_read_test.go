package ops_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
)

func TestActorListAndMe(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	all, err := h.ListActors(ctx, domain.Caller{ActorID: harness.Agent(3).ID})
	if err != nil || len(all) != 12 || all[0].Handle != "agent-0" || all[10].Handle != domain.OwnerHandle {
		t.Fatalf("list: %d %v", len(all), err)
	}
	me, err := h.Me(ctx, domain.Caller{ActorID: harness.Agent(3).ID})
	if err != nil || me.Handle != "agent-3" || me.Can(domain.CapAdmin) {
		t.Fatalf("me: %+v %v", me, err)
	}
	if _, err := h.Me(ctx, domain.Caller{ActorID: uuid.Nil}); !isCode(err, domain.CodeForbidden) {
		t.Errorf("me with no actor: %v", err)
	}
}
