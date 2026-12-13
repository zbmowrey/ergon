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

var tagCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"TagIsAddedOnceAndUpdated", tagAddAndUpdate},
	{"TagPagesByNameWithUses", tagPages},
}

func tagAddAndUpdate(t *testing.T, s Subject) {
	ctx := context.Background()
	bug := domain.Tag{ID: uuid.Must(uuid.NewV7()), Name: "bug", CreatedAt: at}
	other := domain.Tag{ID: uuid.Must(uuid.NewV7()), Name: "bug", CreatedAt: at.Add(1)}
	if err := unit(t, s, func(ctx context.Context) error { return s.Tags.AddTags(ctx, []domain.Tag{bug, other}) }); err != nil {
		t.Fatalf("AddTags: %v", err)
	}
	got, err := s.Tags.Tag(ctx, "bug")
	if err != nil || !reflect.DeepEqual(got, bug) {
		t.Fatalf("Tag:\n got %+v %v\nwant %+v", got, err, bug)
	}
	described := bug
	described.Description, described.Color = new("Something broken"), new("#ff0000")
	if err := unit(t, s, func(ctx context.Context) error { return s.Tags.PutTag(ctx, described) }); err != nil {
		t.Fatalf("PutTag: %v", err)
	}
	if err := unit(t, s, func(ctx context.Context) error { return s.Tags.AddTags(ctx, []domain.Tag{other}) }); err != nil {
		t.Fatalf("AddTags again: %v", err)
	}
	if got, err := s.Tags.Tag(ctx, "bug"); err != nil || !reflect.DeepEqual(got, described) {
		t.Fatalf("after PutTag and AddTags:\n got %+v %v\nwant %+v", got, err, described)
	}
	if _, err := s.Tags.Tag(ctx, "none"); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("Tag of a name never used: %v", err)
	}
}

func tagPages(t *testing.T, s Subject) {
	ctx := context.Background()
	var tags []domain.Tag
	for _, name := range []string{"c", "a", "b"} {
		tags = append(tags, domain.Tag{ID: uuid.Must(uuid.NewV7()), Name: name, CreatedAt: at})
	}
	task := newTask(t, 1, domain.Input{fTags: []string{"b"}})
	if err := unit(t, s, func(ctx context.Context) error {
		if err := s.Tags.AddTags(ctx, tags); err != nil {
			return err
		}
		return s.Tasks.InsertTask(ctx, task)
	}); err != nil {
		t.Fatal(err)
	}
	page, err := s.Tags.Tags(ctx, ops.TagQuery{After: "a", Limit: 1})
	if err != nil || len(page) != 1 || page[0].Tag.Name != "b" || page[0].Uses != 1 {
		t.Fatalf("Tags after a: %+v %v", page, err)
	}
	if page, err := s.Tags.Tags(ctx, ops.TagQuery{After: "c", Limit: 5}); err != nil || len(page) != 0 {
		t.Fatalf("Tags after c: %+v %v", page, err)
	}
}
