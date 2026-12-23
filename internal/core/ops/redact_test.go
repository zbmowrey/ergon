package ops_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

const secret = "hunter2-pasted-by-mistake"

// TestRedactionReplacesTheContentInTheRowAndEveryEvent: S-06 criteria 1 and 2 on the core. A
// task's field, a comment's body, a file's name and its content are redacted; no event holds the
// content any more, the bytes are gone, and each redaction is one event with its reason.
func TestRedactionReplacesTheContentInTheRowAndEveryEvent(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	why := new("pasted by mistake")
	for _, in := range secretRows(t, h, why) {
		got, err := h.Redact(ctx, owner, in)
		high, _ := h.Store.HighWaterSeq(ctx)
		if err != nil || got.EventSeq != high || got.Field != in.Field {
			t.Fatalf("redact %+v: %+v %v (high water %d)", in, got, err, high)
		}
	}
	if n := redactionsHoldNoSecret(t, h, *why); n != 5 {
		t.Errorf("%d redaction events; want 5", n)
	}
	task, _ := h.GetTask(ctx, owner, "ERG-1")
	comments, _ := h.Store.LastComments(ctx, task.ID, 1)
	files, _ := h.Store.TaskAttachments(ctx, task.ID)
	if *task.Description != domain.RedactedMarker || task.Version != 2 || comments[0].Body != domain.RedactedMarker ||
		*files[0].FileName != domain.RedactedMarker || files[0].RedactedAt == nil {
		t.Errorf("after redaction: task %+v, comment %+v, file %+v", task, comments[0], files[0])
	}
	if _, err := h.DownloadAttachment(ctx, owner, files[0].ID.String()); !errors.Is(err, ops.ErrRedacted) {
		t.Errorf("downloading a redacted file: %v; want ops.ErrRedacted", err)
	}
	if n, _ := h.Store.FileBytes(ctx); n != 0 {
		t.Errorf("a redacted file still counts %d bytes", n)
	}
}

// secretRows files ERG-1 holding the secret in its description, a comment and a file, and returns
// the redactions that clear it: the file's name, its title (the name by default) and its content.
func secretRows(t *testing.T, h harness.Core, why *string) []ops.RedactInput {
	t.Helper()
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "t", "description": secret}}); err != nil {
		t.Fatal(err)
	}
	cm, err := h.AddComment(ctx, owner, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Body: new(secret)}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := h.UploadAttachment(ctx, owner, incoming("ERG-1", secret+".txt", secret))
	if err != nil {
		t.Fatal(err)
	}
	file := f.Attachment.ID.String()
	return []ops.RedactInput{
		{Entity: domain.EntityTask, ID: "ERG-1", Field: "description", Reason: why},
		{Entity: domain.EntityComment, ID: cm.Comment.ID.String(), Field: "body", Reason: why},
		{Entity: domain.EntityAttachment, ID: file, Field: "file_name", Reason: why},
		{Entity: domain.EntityAttachment, ID: file, Field: "title", Reason: why},
		{Entity: domain.EntityAttachment, ID: file, Field: domain.FieldContent, Reason: why},
	}
}

// redactionsHoldNoSecret fails for any event still holding the secret, or a redaction's event that
// does not say who and why; it returns how many redaction events there are.
func redactionsHoldNoSecret(t *testing.T, h harness.Core, why string) int {
	t.Helper()
	events, err := h.Store.Events(context.Background(), ops.EventQuery{Through: 100, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range events {
		if slices.ContainsFunc(e.Changes, func(c domain.Change) bool {
			return bytes.Contains(c.Before, []byte(secret)) || bytes.Contains(c.After, []byte(secret))
		}) {
			t.Errorf("event %d (%s) still holds the content", e.Seq, e.Action)
		}
		if e.Action != ops.OpAdminRedact {
			continue
		}
		n++
		if e.Reason == nil || *e.Reason != why || e.Actor != owner.ActorID {
			t.Errorf("the redaction's event %+v does not say who and why", e)
		}
	}
	return n
}

// TestRedactionIsRefused: S-06 criterion 3 (no admin), and E-4's reason, a field there is nothing
// to redact in, and a row that is not there; none writes anything.
func TestRedactionIsRefused(t *testing.T) {
	h := harness.NewCore(t)
	ctx := context.Background()
	if _, err := h.CreateTask(ctx, owner, ops.TaskInput{Fields: domain.Input{"title": "t", "description": secret}}); err != nil {
		t.Fatal(err)
	}
	before, _ := h.Store.HighWaterSeq(ctx)
	agent := domain.Caller{ActorID: harness.Agent(0).ID, Surface: domain.SurfaceAPI, RequestID: "r"}
	why := new("why")
	for _, c := range []struct {
		caller domain.Caller
		in     ops.RedactInput
		code   domain.Code
	}{
		{agent, ops.RedactInput{Entity: domain.EntityTask, ID: "ERG-1", Field: "description", Reason: why}, domain.CodeForbidden},
		{owner, ops.RedactInput{Entity: domain.EntityTask, ID: "ERG-1", Field: "description"}, domain.CodeValidationFailed},
		{owner, ops.RedactInput{Entity: domain.EntityTask, ID: "ERG-1", Field: "type", Reason: why}, domain.CodeValidationFailed},
		{owner, ops.RedactInput{Entity: domain.EntityLane, ID: "any", Field: "name", Reason: why}, domain.CodeValidationFailed},
		{owner, ops.RedactInput{Entity: domain.EntityRun, ID: "any", Field: "run_id", Reason: why}, domain.CodeValidationFailed},
		{owner, ops.RedactInput{Entity: domain.EntityRun, ID: "nope", Field: "title", Reason: why}, domain.CodeNotFound},
		{owner, ops.RedactInput{Entity: domain.EntityRun, ID: harness.CountingID(77).String(), Field: "title", Reason: why}, domain.CodeNotFound},
		{owner, ops.RedactInput{Entity: domain.EntityComment, ID: "nope", Field: "body", Reason: why}, domain.CodeNotFound},
		{owner, ops.RedactInput{Entity: domain.EntityAttachment, ID: harness.CountingID(77).String(), Field: "content", Reason: why}, domain.CodeNotFound},
	} {
		if _, err := h.Redact(ctx, c.caller, c.in); codeOf(err) != c.code {
			t.Errorf("%+v: %v; want %s", c.in, err, c.code)
		}
	}
	if after, _ := h.Store.HighWaterSeq(ctx); after != before {
		t.Errorf("refused redactions wrote %d events", after-before)
	}
}
