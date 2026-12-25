package storetest

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

var laneCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"LaneBuiltinIsThere", laneBuiltin},
	{"LaneRoundTripsAndIsReplaced", laneRoundTrip},
	{"LanesOfOnePositionAreInByteOrderOfTheirKeys", laneOrder},
	{"LaneKeyIsUnique", laneUnique},
}

func unit(t *testing.T, s Subject, fn func(ctx context.Context) error) error {
	t.Helper()
	return s.Unit.Do(context.Background(), fn)
}

// laneBuiltin: a store with no rows still has the lane any (decision W2-13a).
func laneBuiltin(t *testing.T, s Subject) {
	got, err := s.Lanes.Lanes(context.Background())
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], domain.BuiltinLane()) {
		t.Fatalf("Lanes: %+v %v", got, err)
	}
}

func laneRoundTrip(t *testing.T, s Subject) {
	l := domain.Lane{
		ID: uuid.Must(uuid.NewV7()), Key: "opus", Name: "Opus", Description: new("Hard work"), AcceptsFrom: []string{"a b", "sonnet"},
		Guarded: true, LeaseSeconds: new(int64(900)), Position: 3, ArchivedAt: new(at),
	}
	if err := unit(t, s, func(ctx context.Context) error {
		if err := s.Lanes.LockLanes(ctx); err != nil {
			return err
		}
		return s.Lanes.PutLane(ctx, l)
	}); err != nil {
		t.Fatalf("PutLane: %v", err)
	}
	got, err := s.Lanes.Lanes(context.Background())
	if err != nil || len(got) != 2 || !reflect.DeepEqual(got[1], l) {
		t.Fatalf("read back:\n got %+v %v\nwant %+v", got, err, l)
	}
	changed := l
	changed.Key, changed.Name, changed.Description, changed.AcceptsFrom = "renamed", "Opus 5", nil, []string{}
	changed.Guarded, changed.LeaseSeconds, changed.Position, changed.ArchivedAt = false, nil, 0, nil
	if putErr := unit(t, s, func(ctx context.Context) error { return s.Lanes.PutLane(ctx, changed) }); putErr != nil {
		t.Fatalf("PutLane again: %v", putErr)
	}
	got, err = s.Lanes.Lanes(context.Background())
	changed.Key = "opus" // a key never changes
	if err != nil || len(got) != 2 || !reflect.DeepEqual(got[1], changed) || got[0].Key != domain.LaneAny {
		t.Fatalf("replaced, by position then key:\n got %+v %v\nwant %+v", got, err, changed)
	}
}

// laneOrder: a language's order puts ab before a-c, which byte order does not (ERG-2287).
func laneOrder(t *testing.T, s Subject) {
	want := []string{"a-c", "a1", "ab", domain.LaneAny}
	for _, k := range []string{"ab", "a1", "a-c"} {
		l := domain.Lane{ID: uuid.Must(uuid.NewV7()), Key: k, Name: k, AcceptsFrom: []string{}}
		if err := unit(t, s, func(ctx context.Context) error { return s.Lanes.PutLane(ctx, l) }); err != nil {
			t.Fatalf("PutLane %s: %v", k, err)
		}
	}
	got, err := s.Lanes.Lanes(context.Background())
	keys := make([]string, 0, len(got))
	for _, l := range got {
		keys = append(keys, l.Key)
	}
	if err != nil || !slices.Equal(keys, want) {
		t.Fatalf("Lanes: %v %v, want %v", keys, err, want)
	}
}

func laneUnique(t *testing.T, s Subject) {
	again := domain.BuiltinLane()
	again.ID = uuid.Must(uuid.NewV7())
	if err := unit(t, s, func(ctx context.Context) error { return s.Lanes.PutLane(ctx, again) }); err == nil {
		t.Error("a second lane with a key in use was stored")
	}
}
