package storetest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var actorCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"ActorBuiltinsAreThere", actorBuiltins},
	{"ActorRoundTripsAndIsReplaced", actorRoundTrip},
	{"ActorHandleAndOwnerAreUnique", actorUnique},
	{"ActorMissingIsNotFound", actorMissing},
}

func putActor(t *testing.T, s Subject, a domain.Actor) error {
	t.Helper()
	return s.Unit.Do(context.Background(), func(ctx context.Context) error { return s.Actors.PutActor(ctx, a) })
}

func worker(handle string) domain.Actor {
	return domain.Actor{
		ID: uuid.Must(uuid.NewV7()), Handle: handle, DisplayName: "Worker", Kind: domain.ActorAgent,
		AgentKind: new("claude-code"), Capabilities: []domain.Capability{domain.CapRead, domain.CapConsume}, CreatedAt: at,
	}
}

// actorBuiltins: a store with no rows still has the system actor and the owner, with the ids,
// handles, kinds and capabilities of domain.BuiltinActors (decision W2-13a).
func actorBuiltins(t *testing.T, s Subject) {
	ctx := context.Background()
	all, err := s.Actors.Actors(ctx)
	if err != nil || len(all) != 3 || all[0].Handle != domain.OwnerHandle || all[1].Handle != domain.SmokeHandle || all[2].Handle != domain.SystemHandle {
		t.Fatalf("Actors: %+v %v", all, err)
	}
	for _, want := range append(domain.BuiltinActors(at), domain.SmokeActor(at)) {
		got, err := s.Actors.Actor(ctx, want.ID)
		if err != nil {
			t.Fatalf("Actor(%s): %v", want.Handle, err)
		}
		got.CreatedAt = want.CreatedAt
		if !reflect.DeepEqual(got, want) {
			t.Errorf("built-in %s:\n got %+v\nwant %+v", want.Handle, got, want)
		}
	}
}

func actorRoundTrip(t *testing.T, s Subject) {
	a := worker("worker-1")
	a.LastSeenAt = new(at)
	a.HeldAt, a.HeldBy, a.HeldReason = new(at), new(domain.OwnerActorID()), new("lunch") // C-18
	if err := putActor(t, s, a); err != nil {
		t.Fatalf("PutActor: %v", err)
	}
	ctx := context.Background()
	for _, read := range []func() (domain.Actor, error){
		func() (domain.Actor, error) { return s.Actors.Actor(ctx, a.ID) },
		func() (domain.Actor, error) { return s.Actors.ActorByHandle(ctx, "worker-1") },
	} {
		got, err := read()
		if err != nil || !reflect.DeepEqual(got, a) {
			t.Fatalf("read back:\n got %+v %v\nwant %+v", got, err, a)
		}
	}
	changed := a
	changed.Handle, changed.DisplayName, changed.Capabilities, changed.DisabledAt = "renamed", "Worker one", []domain.Capability{}, new(at)
	changed.AgentKind, changed.LastSeenAt = new("codex"), nil
	changed.HeldAt, changed.HeldBy, changed.HeldReason = nil, nil, nil // the hold is let go
	if err := putActor(t, s, changed); err != nil {
		t.Fatalf("PutActor again: %v", err)
	}
	got, err := s.Actors.Actor(ctx, a.ID)
	changed.Handle = "worker-1" // a handle never changes
	if err != nil || !reflect.DeepEqual(got, changed) {
		t.Fatalf("replaced:\n got %+v %v\nwant %+v", got, err, changed)
	}
}

func actorUnique(t *testing.T, s Subject) {
	if err := putActor(t, s, worker("worker-1")); err != nil {
		t.Fatal(err)
	}
	if err := putActor(t, s, worker("worker-1")); err == nil {
		t.Error("a second actor with a handle in use was stored")
	}
	owner := worker("boss")
	owner.Kind, owner.AgentKind, owner.IsOwner = domain.ActorHuman, nil, true
	if err := putActor(t, s, owner); err == nil {
		t.Error("a second owner was stored (D-10)")
	}
}

func actorMissing(t *testing.T, s Subject) {
	ctx := context.Background()
	if _, err := s.Actors.Actor(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("Actor: want ErrNotFound, got %v", err)
	}
	if _, err := s.Actors.ActorByHandle(ctx, "nobody"); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("ActorByHandle: want ErrNotFound, got %v", err)
	}
}
