package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The login user row carries its actor, and the dashboard calls the core as that actor (SP-10,
// decision W2-18a).

// blindActor saves an agent that holds no capability, so every operation refuses it (forbidden).
// actor.save is an upsert, so the row a run before this one left is saved again as it is.
func blindActor(t *testing.T, client *laraveltest.Client) domain.Actor {
	t.Helper()
	ctx := client.Context()
	saved, err := services.From(ctx).Core.SaveActor(ctx, ownerCaller, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "w218-blind", DisplayName: "Blind", Kind: domain.ActorAgent, AgentKind: new("test"), Capabilities: []domain.Capability{},
	}})
	if err != nil {
		t.Fatalf("actor.save: %v", err)
	}
	return saved.Actor
}

func TestALoginUserSignsInAsTheOwnerUnlessItNamesAnotherActor(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	if user.ActorID != domain.OwnerActorID().String() {
		t.Errorf("a new login user speaks as %q, want the owner %s", user.ActorID, domain.OwnerActorID())
	}
	if got := services.UserCaller(user.ActorID, "r").ActorID; got != domain.OwnerActorID() {
		t.Errorf("the caller names %s, want the owner", got)
	}
	if got := services.UserCaller("not-an-id", "r").ActorID; got.String() != "00000000-0000-0000-0000-000000000000" {
		t.Errorf("an id that does not parse gave actor %s; want none, which the core refuses", got)
	}
}

// The task channel asks the core as the user's own actor: the owner's user may listen to a task,
// a user tied to an actor without read may not.
func TestTheTaskChannelAsksAsTheUsersActor(t *testing.T) {
	client := tests.New(t, laraveltest.Env(reverbNowhere()))
	task := fileTask(t, client)
	actor := blindActor(t, client).ID.String()
	owner := client.Create(factories.User)
	blind := client.Create(factories.User, func(u *models.User) { u.ActorID = actor })

	if got := authorize(client.ActingAs(&owner), "private-ergon.task."+task); got != 200 {
		t.Errorf("the owner's user: got %d, want 200", got)
	}
	if got := authorize(client.ActingAs(&blind), "private-ergon.task."+task); got != 403 {
		t.Errorf("a user whose actor may not read: got %d, want 403", got)
	}
}
