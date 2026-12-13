package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

func TestAttachmentsAreCappedPerTaskAndIncludedFifty(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	add := ops.AttachmentAdd{Task: "ERG-1", Attachment: domain.AttachmentInput{Kind: domain.AttachmentPath, Path: new("a")}}
	for range domain.AttachmentsMax {
		if _, err := h.AddAttachment(ctx, owner, add); err != nil {
			t.Fatalf("attachment.add: %v", err)
		}
	}
	_, err := h.AddAttachment(ctx, owner, add)
	if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeLimitExceeded || r.Limit != "attachments_per_task" || r.Max != domain.AttachmentsMax {
		t.Errorf("the 101st attachment: %v", err)
	}
	got, err := h.GetTaskWith(ctx, owner, "ERG-1", []string{ops.IncludeAttachments})
	if err != nil || len(got.Attachments) != ops.IncludeMax {
		t.Errorf("include: %d attachments, %v; want the first %d", len(got.Attachments), err, ops.IncludeMax)
	}
	if got, err = h.GetTaskWith(ctx, owner, "ERG-1", nil); err != nil || got.Attachments != nil {
		t.Errorf("no include: %v %v", got.Attachments, err)
	}
	if _, err = h.GetTaskWith(ctx, owner, "ERG-404", []string{ops.IncludeAttachments}); err == nil {
		t.Error("an unknown task was read")
	}
}
