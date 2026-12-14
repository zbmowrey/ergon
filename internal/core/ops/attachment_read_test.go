package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestAttachmentGetReadsOneByItsID: attachment.get reads one attachment's fields by its id; a
// reference that is no id, or the id of none, is not_found.
func TestAttachmentGetReadsOneByItsID(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	added, err := h.AddAttachment(ctx, owner, ops.AttachmentAdd{Task: "ERG-1", Attachment: domain.AttachmentInput{Kind: "path", Path: new("docs/a.md")}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := h.GetAttachment(ctx, owner, added.Attachment.ID.String()); err != nil || got.ID != added.Attachment.ID || *got.Path != "docs/a.md" {
		t.Errorf("attachment.get: %+v %v", got, err)
	}
	for _, ref := range []string{"x", harness.CountingID(9999).String()} {
		if _, err := h.GetAttachment(ctx, owner, ref); !isCode(err, domain.CodeNotFound) {
			t.Errorf("attachment.get %s: %v, want not_found", ref, err)
		}
	}
}
