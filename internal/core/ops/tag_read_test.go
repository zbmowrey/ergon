package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func TestTagListCountsUses(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	agent := domain.Caller{ActorID: harness.Agent(0).ID}
	for _, tags := range [][]string{{"bug", "ci"}, {"Bug"}} {
		if _, err := h.CreateTask(ctx, agent, ops.TaskInput{Fields: domain.Input{"title": "x", "tags": tags}}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := h.ListTags(ctx, agent, ops.TagPageQuery{Limit: 1})
	if err != nil || len(page.Tags) != 1 || !page.More || page.Tags[0].Tag.Name != "bug" || page.Tags[0].Uses != 2 {
		t.Fatalf("first page: %+v %v", page, err)
	}
	page, err = h.ListTags(ctx, agent, ops.TagPageQuery{After: "bug"})
	if err != nil || len(page.Tags) != 1 || page.More || page.Tags[0].Tag.Name != "ci" || page.Tags[0].Uses != 1 {
		t.Fatalf("second page: %+v %v", page, err)
	}
	if _, err := h.ListTags(ctx, agent, ops.TagPageQuery{Limit: ops.PageMax + 1}); !isCode(err, domain.CodeValidationFailed) {
		t.Errorf("a page too large: %v", err)
	}
}
