package ops_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func TestActorListAndMe(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	all, err := h.ListActors(ctx, domain.Caller{ActorID: harness.Agent(3).ID})
	if err != nil || len(all) != 13 || all[0].Handle != "agent-0" || all[10].Handle != domain.OwnerHandle {
		t.Fatalf("list: %d %v", len(all), err)
	}
	me, err := h.Me(ctx, domain.Caller{ActorID: harness.Agent(3).ID})
	if err != nil || me.Actor.Handle != "agent-3" || me.Actor.Can(domain.CapAdmin) || me.Credential != nil || len(me.Capabilities) != 3 {
		t.Fatalf("me: %+v %v", me, err)
	}
	if _, err := h.Me(ctx, domain.Caller{ActorID: uuid.Nil}); !isCode(err, domain.CodeForbidden) {
		t.Errorf("me with no actor: %v", err)
	}
}

// TestMeWithATokenNamesItsCredentialAndNarrows: actor.me with a read token answers the credential
// and read alone (04#3.3).
func TestMeWithATokenNamesItsCredentialAndNarrows(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	issued, err := h.IssueCredential(ctx, domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceUI}, ops.CredentialIssueInput{
		Credential: domain.CredentialIssue{Actor: "agent-3", Name: "reader", Scopes: []domain.Capability{domain.CapRead}},
	})
	if err != nil {
		t.Fatal(err)
	}
	scoped := domain.Caller{ActorID: harness.Agent(3).ID, Scopes: issued.Credential.Scopes, Credential: issued.Credential.ID}
	if me, err := h.Me(ctx, scoped); err != nil || me.Credential == nil || me.Credential.ID != issued.Credential.ID || len(me.Capabilities) != 1 {
		t.Errorf("me with a read token: %+v %v", me, err)
	}
}
