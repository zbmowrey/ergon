package storetest

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

var viewCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"ViewBuiltinsAreThere", viewBuiltins},
	{"ViewRoundTripsAndIsReplaced", viewRoundTrip},
	{"ViewSlugAndDefaultAreUnique", viewUnique},
	{"ViewBuiltinIsNeverDeleted", viewBuiltinKept},
}

// viewBuiltins: a store with no rows still has the three built-in views (SV-4), in menu order.
func viewBuiltins(t *testing.T, s Subject) {
	got, err := s.Views.Views(context.Background())
	if err != nil || !reflect.DeepEqual(got, domain.BuiltinViews(domain.ViewsBuiltAt())) {
		t.Fatalf("Views:\n got %+v %v\nwant %+v", got, err, domain.BuiltinViews(domain.ViewsBuiltAt()))
	}
}

func putView(t *testing.T, s Subject, v domain.View) error {
	t.Helper()
	return unit(t, s, func(ctx context.Context) error {
		if err := s.Views.LockViews(ctx); err != nil {
			return err
		}
		return s.Views.PutView(ctx, v)
	})
}

func viewRoundTrip(t *testing.T, s Subject) {
	v := domain.View{
		ID: uuid.Must(uuid.NewV7()), Slug: "my-board", Name: "My board", Kind: domain.ViewBoard, Query: "lane=opus&by=lane",
		IsDefault: true, Position: 1, CreatedAt: at, UpdatedAt: at, Version: 1,
	}
	if err := putView(t, s, v); err != nil {
		t.Fatalf("PutView: %v", err)
	}
	got, err := s.Views.Views(context.Background())
	if err != nil || len(got) != 4 || !reflect.DeepEqual(got[2], v) {
		t.Fatalf("read back, by position then name:\n got %+v %v\nwant %+v", got, err, v)
	}
	changed := v
	changed.Slug, changed.Name, changed.Kind, changed.Query, changed.IsDefault = "mine", "Mine", domain.ViewList, "", false
	changed.Position, changed.Hidden, changed.UpdatedAt, changed.Version = 9, true, at.Add(time.Hour), 2
	changed.Builtin, changed.CreatedAt = true, at.Add(time.Hour) // never changed once written
	if err = putView(t, s, changed); err != nil {
		t.Fatalf("PutView again: %v", err)
	}
	got, err = s.Views.Views(context.Background())
	changed.Builtin, changed.CreatedAt = false, at
	if err != nil || len(got) != 4 || !reflect.DeepEqual(got[3], changed) {
		t.Fatalf("replaced:\n got %+v %v\nwant %+v", got, err, changed)
	}
	if err = unit(t, s, func(ctx context.Context) error { return s.Views.DeleteView(ctx, v.ID) }); err != nil {
		t.Fatalf("DeleteView: %v", err)
	}
	if got, err = s.Views.Views(context.Background()); err != nil || !reflect.DeepEqual(got, domain.BuiltinViews(domain.ViewsBuiltAt())) {
		t.Fatalf("deleted: the others are unchanged:\n got %+v %v", got, err)
	}
}

func viewUnique(t *testing.T, s Subject) {
	again := domain.BuiltinViews(domain.ViewsBuiltAt())[0]
	again.ID = uuid.Must(uuid.NewV7())
	if err := putView(t, s, again); err == nil {
		t.Error("a second view with a slug in use was stored")
	}
	first := domain.View{ID: uuid.Must(uuid.NewV7()), Slug: "left", Name: "Left", Kind: domain.ViewList, IsDefault: true, CreatedAt: at, UpdatedAt: at, Version: 1}
	second := first
	second.ID, second.Slug, second.Name = uuid.Must(uuid.NewV7()), "right", "Right"
	if err := putView(t, s, first); err != nil {
		t.Fatalf("PutView: %v", err)
	}
	if err := putView(t, s, second); err == nil {
		t.Error("a second default view was stored")
	}
}

// viewBuiltinKept: DeleteView never removes a built-in view, whatever the core asks (SV-4).
func viewBuiltinKept(t *testing.T, s Subject) {
	id := domain.BuiltinViews(domain.ViewsBuiltAt())[0].ID
	_ = unit(t, s, func(ctx context.Context) error { return s.Views.DeleteView(ctx, id) })
	got, err := s.Views.Views(context.Background())
	if err != nil || len(got) != 3 {
		t.Fatalf("a built-in view was deleted: %+v %v", got, err)
	}
}
