package ops_test

import (
	"context"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestTheSummaryHoldsTheLastThreeNotesOldestFirst: P-20 criterion 1 in the core.
func TestTheSummaryHoldsTheLastThreeNotesOldestFirst(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	if got, err := h.SummarizeTask(ctx, ownerCaller, "ERG-1"); err != nil || got.Task.Key != "ERG-1" || len(got.Notes) != 0 {
		t.Fatalf("no notes yet: %+v %v", got, err)
	}
	for _, body := range []string{"a", "b", "c", "d"} {
		if _, err := h.AddComment(ctx, ownerCaller, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Body: new(body)}}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := h.SummarizeTask(ctx, ownerCaller, "ERG-1")
	bodies := make([]string, 0, len(got.Notes))
	for _, n := range got.Notes {
		bodies = append(bodies, n.Body)
	}
	if err != nil || !slices.Equal(bodies, []string{"b", "c", "d"}) {
		t.Errorf("the last three notes: %v %v", bodies, err)
	}
}

// TestAnUnknownKeyNamesTheClosestKeys: P-20 criterion 2 in the core, on both views of task.get.
func TestAnUnknownKeyNamesTheClosestKeys(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	for _, title := range []string{"one", "two", "three", "four"} {
		if _, err := h.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": title}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		ref  string
		want []string
	}{
		{"ERG-9", []string{"ERG-4", "ERG-3", "ERG-2"}},
		{"erh-0", []string{"ERG-1", "ERG-2", "ERG-3"}},
		{"ERG-x", nil},
		{harness.CountingID(77).String(), nil},
	} {
		_, err := h.SummarizeTask(ctx, ownerCaller, c.ref)
		_, full := h.GetTaskWith(ctx, ownerCaller, c.ref, nil)
		for _, err := range []error{err, full} {
			r, ok := domain.RefusalOf(err)
			if !ok || r.Code != domain.CodeNotFound || r.Entity != domain.EntityTask || !slices.Equal(r.Closest, c.want) {
				t.Errorf("%s: %v closest %v, want not_found naming %v", c.ref, err, r, c.want)
			}
		}
	}
}
