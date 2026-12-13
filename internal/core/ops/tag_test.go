package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func TestATagIsMadeByItsFirstUseAndThenDescribed(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	if _, err := h.UpdateTag(ctx, agent, ops.TagUpdateInput{Name: "bug", Patch: domain.TagPatch{"color": new("#ff0000")}}); !isCode(err, domain.CodeNotFound) {
		t.Fatalf("a tag no task used: %v", err)
	}
	for _, tags := range [][]string{{"bug", "ci"}, {"Bug"}} {
		if _, err := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "x", "tags": tags}}); err != nil {
			t.Fatal(err)
		}
	}
	tag, err := h.UpdateTag(ctx, agent, ops.TagUpdateInput{Name: "BUG", Patch: domain.TagPatch{"color": new("#ff0000")}, Reason: new("red")})
	if err != nil || tag.Name != "bug" || *tag.Color != "#ff0000" {
		t.Fatalf("update: %+v %v", tag, err)
	}
	if _, err := h.UpdateTag(ctx, agent, ops.TagUpdateInput{Name: "bug", Patch: domain.TagPatch{"color": new("#ff0000")}}); err != nil {
		t.Fatalf("the same again: %v", err)
	}
	if _, err := h.UpdateTag(ctx, agent, ops.TagUpdateInput{Name: "bug", Patch: domain.TagPatch{"name": new("x")}}); !isCode(err, domain.CodeFieldNotWritable) {
		t.Errorf("renaming: %v", err)
	}
	if high, _ := h.Store.HighWaterSeq(ctx); high != 3 {
		t.Errorf("%d events; want two tasks and one update", high)
	}
}
