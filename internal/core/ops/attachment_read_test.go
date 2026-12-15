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

// TestAttachmentListPagesByKindAndRole: a task's attachments, a page at a time, oldest first.
func TestAttachmentListPagesByKindAndRole(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	for _, title := range []string{"one", "two"} {
		if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": title}}); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for _, in := range []domain.AttachmentInput{
		{Kind: "link", URL: new("https://example.test/a")},
		{Kind: "path", Path: new("docs/a.md"), Role: new("evidence")},
		{Kind: "link", URL: new("https://example.test/b")},
	} {
		got, err := h.AddAttachment(ctx, owner, ops.AttachmentAdd{Task: "ERG-1", Attachment: in})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.Attachment.ID.String())
	}
	first, err := h.ListAttachments(ctx, owner, ops.AttachmentList{Task: "ERG-1", Limit: 2})
	if err != nil || len(first.Attachments) != 2 || !first.More || first.Attachments[0].ID.String() != ids[0] {
		t.Fatalf("first page: %+v %v", first, err)
	}
	rest, err := h.ListAttachments(ctx, owner, ops.AttachmentList{Task: "ERG-1", Cursor: ids[1]})
	if err != nil || len(rest.Attachments) != 1 || rest.More || rest.Attachments[0].ID.String() != ids[2] {
		t.Fatalf("second page: %+v %v", rest, err)
	}
	listRefused(t, h, ids[0])
}

// listRefused: a cursor of another task and a kind or role that is not one are refused.
func listRefused(t *testing.T, h harness.Core, first string) {
	t.Helper()
	for what, in := range map[string]ops.AttachmentList{
		"a cursor of another task": {Task: "ERG-2", Cursor: first},
		"a kind that is not one":   {Task: "ERG-1", Kind: new("diary")},
		"a role that is not one":   {Task: "ERG-1", Role: new("boss")},
	} {
		if _, err := h.ListAttachments(context.Background(), owner, in); err == nil {
			t.Errorf("%s was read", what)
		}
	}
}
