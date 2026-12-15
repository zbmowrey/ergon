package postgres_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/store/postgres"
)

// TestRedactionRewritesOnlyTheChangesOfEvents: E-7 over PostgreSQL. admin.redact replaces the
// content in the rows and the events and deletes the file's chunks; the trigger lets only that
// through, and only in a transaction that asked for it (schema 0019).
func TestRedactionRewritesOnlyTheChangesOfEvents(t *testing.T) {
	pool := scratchSchema(t)
	ctx := context.Background()
	redactAll(t, newCore(t, pool))
	var held, chunks, bodies int
	err := pool.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM events WHERE changes::text LIKE '%' || $1 || '%'),
		(SELECT count(*) FROM attachment_chunks), (SELECT count(*) FROM comments WHERE body = $1)`, secret).Scan(&held, &chunks, &bodies)
	if err != nil || held != 0 || chunks != 0 || bodies != 0 {
		t.Errorf("after redaction: %d events hold the content, %d chunks, %d comments (%v)", held, chunks, bodies, err)
	}
	store := postgres.New(postgres.TxUnit{DB: pool}.Handle)
	if n, ferr := store.FileBytes(ctx); ferr != nil || n != 0 {
		t.Errorf("a redacted file still counts %d bytes (%v)", n, ferr)
	}
	if files, ferr := store.TaskAttachments(ctx, taskOne(t, pool)); ferr != nil || len(files) != 1 || files[0].RedactedAt == nil {
		t.Errorf("the redacted file reads back as %+v (%v)", files, ferr)
	}
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "SELECT set_config('ergon.redaction', 'on', true)"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE events SET reason = 'rewritten' WHERE seq = 1"); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("a redaction's transaction changed an event's reason: %v", err)
	}
}

const secret = "hunter2-pasted-by-mistake"

// taskOne is the id of the first task filed.
func taskOne(t *testing.T, pool *sql.DB) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRowContext(context.Background(), "SELECT id FROM tasks WHERE number = 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// redactAll files a task holding the secret in its owner's words, a comment and a file, and
// redacts all three.
func redactAll(t *testing.T, core *ops.Core) {
	t.Helper()
	ctx := context.Background()
	caller := domain.Caller{ActorID: actor, Surface: domain.SurfaceAPI}
	if _, err := core.CreateTask(ctx, caller, ops.TaskInput{Fields: domain.Input{"title": "t", "owner_words": secret}}); err != nil {
		t.Fatal(err)
	}
	cm, err := core.AddComment(ctx, caller, ops.CommentAdd{Task: "ERG-1", Comment: domain.CommentInput{Body: new(secret)}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := core.UploadAttachment(ctx, caller, ops.AttachmentUpload{Task: "ERG-1", File: domain.FileInput{FileName: "a.txt", Size: int64(len(secret))}, Body: strings.NewReader(secret)})
	if err != nil {
		t.Fatal(err)
	}
	why := new("pasted by mistake")
	for _, in := range []ops.RedactInput{
		{Entity: domain.EntityTask, ID: "ERG-1", Field: "owner_words", Reason: why},
		{Entity: domain.EntityComment, ID: cm.Comment.ID.String(), Field: "body", Reason: why},
		{Entity: domain.EntityAttachment, ID: f.Attachment.ID.String(), Field: domain.FieldContent, Reason: why},
	} {
		if _, rerr := core.Redact(ctx, caller, in); rerr != nil {
			t.Fatalf("redact %+v: %v", in, rerr)
		}
	}
}
