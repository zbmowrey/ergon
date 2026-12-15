package ops_test

import (
	"context"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestAnUploadIsStoredOnceWithOneEvent: attachment.upload files the file with one event and leaves
// the task's version (P-11 criterion 1); the same bytes again answer the first file with no event
// (criterion 3); a call without bytes is a fault of the caller's code, not a refusal.
func TestAnUploadIsStoredOnceWithOneEvent(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "one"}}); err != nil {
		t.Fatal(err)
	}
	before, _ := h.Store.HighWaterSeq(ctx)
	got, err := h.UploadAttachment(ctx, owner, incoming("ERG-1", "run.log", "a log line\n"))
	middle, _ := h.Store.HighWaterSeq(ctx)
	again, aerr := h.UploadAttachment(ctx, owner, incoming("ERG-1", "copy.log", "a log line\n"))
	after, _ := h.Store.HighWaterSeq(ctx)
	if err != nil || got.Deduplicated || got.Task.Version != 1 || middle != before+1 {
		t.Fatalf("upload: %+v %v; events %d to %d", got, err, before, middle)
	}
	if aerr != nil || !again.Deduplicated || again.Attachment.ID != got.Attachment.ID || after != middle {
		t.Errorf("the same bytes again: %+v %v; events %d to %d", again, aerr, middle, after)
	}
	if _, err := h.UploadAttachment(ctx, owner, ops.AttachmentUpload{Task: "ERG-1", File: domain.FileInput{FileName: "a"}}); err == nil {
		t.Error("an upload with no body was taken")
	}
}
