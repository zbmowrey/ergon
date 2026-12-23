package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// Custom text PostgreSQL cannot store is the caller's fault, never its error, and what it can
// store is still taken (ERG-1770).
func TestCustomTextPostgresCannotStoreIsRefused(t *testing.T) {
	core := newCore(t, scratchSchema(t))
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	esc := string(rune(92)) + "u"
	for custom, refused := range map[string]bool{
		`{"k":1e400}`:                            false,
		`{"k":"` + esc + `d83d` + esc + `de80"}`: false,
		`{"k":"` + esc + `0000","k":"ok"}`:       true,
		`{"a":{"k":"` + esc + `0000","k":"ok"}}`: true,
		`{"k":"` + esc + `d800"}`:                true,
		`{"` + esc + `dc00":1}`:                  true,
	} {
		_, err := core.CreateTask(context.Background(), c, ops.TaskInput{Fields: domain.Input{"title": "t", "custom": json.RawMessage(custom)}})
		ref, ok := domain.RefusalOf(err)
		if refused && (!ok || ref.Code != domain.CodeValidationFailed) || !refused && err != nil {
			t.Errorf("%s: refused %v, got %v", custom, refused, err)
		}
	}
}

// Text outside a task's fields is refused too: a comment's by its own check, a question's by the
// check every write gets (ERG-1770).
func TestOtherTextPostgresCannotStoreIsRefused(t *testing.T) {
	core := newCore(t, scratchSchema(t))
	ctx := context.Background()
	c := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	task, err := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "t"}})
	if err != nil {
		t.Fatal(err)
	}
	bad := "a" + string(rune(0))
	_, commented := core.AddComment(ctx, c, ops.CommentAdd{Task: task.Key, Comment: domain.CommentInput{Body: &bad}})
	_, reasoned := core.CreateTask(ctx, c, ops.TaskInput{Fields: domain.Input{"title": "t"}, Inherit: []string{bad}})
	_, tagged := core.TagTask(ctx, c, ops.TaskTagInput{Task: task.Key, Names: []string{"ok"}, Reason: &bad})
	for what, err := range map[string]error{"comment": commented, "inherit": reasoned, "reason": tagged} {
		if ref, ok := domain.RefusalOf(err); !ok || ref.Code != domain.CodeValidationFailed {
			t.Errorf("%s: %v; want validation_failed", what, err)
		}
	}
}
