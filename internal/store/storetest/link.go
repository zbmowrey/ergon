package storetest

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var linkCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"LinksAreFoundFromEitherEndAndRemoved", linksBothEnds},
	{"ALinkIsOncePerPairAndKind", linkOnce},
	{"DependsOnOfReadsManyTasksLinksInOneRead", dependsOnOf},
}

// dependsOnOf: the depends_on links out of any of the tasks named, by the task they leave (W6-04).
func dependsOnOf(t *testing.T, s Subject) {
	ctx := context.Background()
	tk := linkRig(t, s)
	links := []domain.Link{
		newLink(tk[1].ID, tk[0].ID, domain.LinkDependsOn, at), newLink(tk[0].ID, tk[2].ID, domain.LinkDependsOn, at),
		newLink(tk[2].ID, tk[1].ID, domain.LinkFollowUpOf, at),
	}
	if err := unit(t, s, func(ctx context.Context) error {
		for _, l := range links {
			if err := s.Links.InsertLink(ctx, l); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("InsertLink: %v", err)
	}
	got, err := s.Links.DependsOnOf(ctx, []uuid.UUID{tk[2].ID, tk[1].ID, tk[0].ID})
	if err != nil || len(got) != 2 || bytes.Compare(got[0].From[:], got[1].From[:]) > 0 || got[0].Kind != domain.LinkDependsOn {
		t.Fatalf("DependsOnOf: %+v %v; want both depends_on links, by the task they leave", got, err)
	}
	if got, err := s.Links.DependsOnOf(ctx, nil); err != nil || len(got) != 0 {
		t.Fatalf("DependsOnOf of none: %+v %v", got, err)
	}
}

// linkRig files three tasks and returns them.
func linkRig(t *testing.T, s Subject) []domain.Task {
	t.Helper()
	tasks := []domain.Task{newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{}), newTask(t, 3, domain.Input{})}
	if err := unit(t, s, func(ctx context.Context) error {
		for _, tk := range tasks {
			if err := s.Tasks.InsertTask(ctx, tk); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("InsertTask: %v", err)
	}
	return tasks
}

func newLink(from, to uuid.UUID, kind string, created time.Time) domain.Link {
	return domain.Link{ID: uuid.Must(uuid.NewV7()), From: from, To: to, Kind: kind, CreatedBy: domain.OwnerActorID(), CreatedAt: created}
}

func linksBothEnds(t *testing.T, s Subject) {
	ctx := context.Background()
	tk := linkRig(t, s)
	dep := newLink(tk[0].ID, tk[1].ID, domain.LinkDependsOn, at)
	dep.Note = new("schema first")
	dep2 := newLink(tk[0].ID, tk[2].ID, domain.LinkDependsOn, at.Add(time.Millisecond))
	follow := newLink(tk[2].ID, tk[1].ID, domain.LinkFollowUpOf, at.Add(2*time.Millisecond))
	if err := unit(t, s, func(ctx context.Context) error {
		if err := s.Links.LockGraph(ctx); err != nil {
			return err
		}
		for _, l := range []domain.Link{follow, dep2, dep} {
			if err := s.Links.InsertLink(ctx, l); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("InsertLink: %v", err)
	}
	if got, err := s.Links.TaskLinks(ctx, tk[1].ID); err != nil || !reflect.DeepEqual(got, []domain.Link{dep, follow}) {
		t.Fatalf("TaskLinks of the to end:\n got %+v %v", got, err)
	}
	if got, err := s.Links.DependsOn(ctx, tk[0].ID); err != nil || len(got) != 2 || got[0].Kind != domain.LinkDependsOn {
		t.Fatalf("DependsOn: %+v %v", got, err)
	}
	if got, err := s.Links.DependsOn(ctx, tk[2].ID); err != nil || len(got) != 0 {
		t.Fatalf("DependsOn counts only depends_on: %+v %v", got, err)
	}
	linkRemoved(t, s, dep, dep2)
}

// linkRemoved reads dep by its id, removes it and finds only dep2 left on their from task.
func linkRemoved(t *testing.T, s Subject, dep, dep2 domain.Link) {
	t.Helper()
	ctx := context.Background()
	if got, err := s.Links.Link(ctx, dep.ID); err != nil || !reflect.DeepEqual(got, dep) {
		t.Fatalf("Link: %+v %v", got, err)
	}
	if err := unit(t, s, func(ctx context.Context) error { return s.Links.DeleteLink(ctx, dep.ID) }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Links.Link(ctx, dep.ID); !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("a removed link: %v", err)
	}
	if got, err := s.Links.TaskLinks(ctx, dep.From); err != nil || !reflect.DeepEqual(got, []domain.Link{dep2}) {
		t.Fatalf("TaskLinks after the removal: %+v %v", got, err)
	}
}

func linkOnce(t *testing.T, s Subject) {
	ctx := context.Background()
	tk := linkRig(t, s)
	first := newLink(tk[0].ID, tk[1].ID, domain.LinkRelatedTo, at)
	if err := unit(t, s, func(ctx context.Context) error { return s.Links.InsertLink(ctx, first) }); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Links.FindLink(ctx, tk[0].ID, tk[1].ID, domain.LinkRelatedTo); err != nil || got.ID != first.ID {
		t.Fatalf("FindLink: %+v %v", got, err)
	}
	if _, err := s.Links.FindLink(ctx, tk[0].ID, tk[1].ID, domain.LinkDependsOn); !errors.Is(err, ops.ErrNotFound) {
		t.Fatalf("FindLink of another kind: %v", err)
	}
	again := newLink(tk[0].ID, tk[1].ID, domain.LinkRelatedTo, at.Add(time.Millisecond))
	if err := unit(t, s, func(ctx context.Context) error { return s.Links.InsertLink(ctx, again) }); err == nil {
		t.Fatal("a second related_to link between the same tasks was stored")
	}
}
