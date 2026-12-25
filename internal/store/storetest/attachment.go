package storetest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"testing"
	"testing/iotest"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var attachmentCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"AttachmentsAreKeptByTaskOldestFirst", attachmentsByTask},
	{"AFileKeepsItsFieldsAndIsFoundByChecksum", fileFields},
	{"AnAttachmentUpdateWritesRoleTitleDescriptionAndRemoval", attachmentUpdate},
	{"AttachmentPagesFilterByKindRoleAndRemoval", attachmentPages},
	{"AFullAttachmentPageTellsOfTheNext", attachmentFullPage},
	{"BlobRoundTripsEverySize", blobRoundTrip},
	{"BlobNeverStoredReadsEmpty", blobMissing},
	{"BlobRollsBackWithItsUnit", blobRollsBack},
	{"BlobPutStopsAtTheReadersError", blobReaderError},
	{"BlobPutTwiceUnderOneIDIsRefused", blobTwice},
}

func attachmentsByTask(t *testing.T, s Subject) {
	ctx := context.Background()
	one, two := newTask(t, 1, domain.Input{}), newTask(t, 2, domain.Input{})
	link := domain.Attachment{
		ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Kind: domain.AttachmentLink, Role: domain.RoleContext,
		Title: new("Spec"), URL: new("https://example.com/spec"), AddedBy: domain.OwnerActorID(), CreatedAt: at,
	}
	commit := domain.Attachment{
		ID: uuid.Must(uuid.NewV7()), TaskID: one.ID, Kind: domain.AttachmentCommit, Role: domain.RoleEvidence,
		Description: new("The fix"), Repo: new("zbmowrey/ergon"), Ref: new("0123abc"), Locator: new("L10-L20"),
		AddedBy: domain.OwnerActorID(), CreatedAt: at.Add(1000),
	}
	elsewhere := domain.Attachment{
		ID: uuid.Must(uuid.NewV7()), TaskID: two.ID, Kind: domain.AttachmentKnowledge, Role: domain.RoleOther,
		ExternalSystem: new("know"), ExternalID: new("ergon-map"), AddedBy: domain.OwnerActorID(), CreatedAt: at,
	}
	attach(t, s, []domain.Task{one, two}, commit, link, elsewhere)
	got, err := s.Attachments.TaskAttachments(ctx, one.ID)
	if want := []domain.Attachment{link, commit}; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("TaskAttachments:\n got %+v %v\nwant %+v", got, err, want)
	}
	if none, err := s.Attachments.TaskAttachments(ctx, uuid.Must(uuid.NewV7())); err != nil || len(none) != 0 {
		t.Errorf("TaskAttachments of a task with none: %v %v", none, err)
	}
}

// attach stores the tasks and then the attachments, in one unit.
func attach(t *testing.T, s Subject, tasks []domain.Task, as ...domain.Attachment) {
	t.Helper()
	if err := unit(t, s, func(ctx context.Context) error {
		for _, tk := range tasks {
			if err := s.Tasks.InsertTask(ctx, tk); err != nil {
				return err
			}
		}
		for _, a := range as {
			if err := s.Attachments.InsertAttachment(ctx, a); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("InsertAttachment: %v", err)
	}
}

const sumA = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

func fileOn(task uuid.UUID, sum string, size int64) domain.Attachment {
	return domain.Attachment{
		ID: uuid.Must(uuid.NewV7()), TaskID: task, Kind: domain.AttachmentFile, Role: domain.RoleContext, Title: new("log.txt"),
		AddedBy: domain.OwnerActorID(), CreatedAt: at, FileName: new("log.txt"), MediaType: new("text/plain; charset=utf-8"),
		SizeBytes: &size, SHA256: &sum,
	}
}

func fileFields(t *testing.T, s Subject) {
	ctx := context.Background()
	tk := newTask(t, 1, domain.Input{})
	f := fileOn(tk.ID, sumA, 3)
	g := fileOn(tk.ID, "00"+sumA[2:], 4)
	attach(t, s, []domain.Task{tk}, f, g)
	if got, err := s.Attachments.Attachment(ctx, f.ID); err != nil || !reflect.DeepEqual(got, f) {
		t.Fatalf("Attachment:\n got %+v %v\nwant %+v", got, err, f)
	}
	if got, err := s.Attachments.TaskFile(ctx, tk.ID, sumA); err != nil || got.ID != f.ID {
		t.Errorf("TaskFile by its checksum: %+v %v", got, err)
	}
	if _, err := s.Attachments.TaskFile(ctx, tk.ID, "ff"+sumA[2:]); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("TaskFile of a checksum not there: %v, want ops.ErrNotFound", err)
	}
	if _, err := s.Attachments.Attachment(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("Attachment of an id not there: %v, want ops.ErrNotFound", err)
	}
	if n, err := s.Attachments.FileBytes(ctx); err != nil || n != 7 {
		t.Errorf("FileBytes: %d %v, want 7", n, err)
	}
}

func attachmentUpdate(t *testing.T, s Subject) {
	ctx := context.Background()
	tk := newTask(t, 1, domain.Input{})
	f := fileOn(tk.ID, sumA, 3)
	attach(t, s, []domain.Task{tk}, f)
	removed, by := at.Add(5000), domain.OwnerActorID()
	want := f
	want.Role, want.Title, want.Description, want.RemovedAt, want.RemovedBy = domain.RoleEvidence, nil, new("Why"), &removed, &by
	changed := want
	changed.Kind, changed.FileName = domain.AttachmentLink, new("other") // not written
	if err := unit(t, s, func(ctx context.Context) error { return s.Attachments.UpdateAttachment(ctx, changed) }); err != nil {
		t.Fatalf("UpdateAttachment: %v", err)
	}
	if got, err := s.Attachments.Attachment(ctx, f.ID); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("after UpdateAttachment:\n got %+v %v\nwant %+v", got, err, want)
	}
	missing := f
	missing.ID = uuid.Must(uuid.NewV7())
	if err := unit(t, s, func(ctx context.Context) error { return s.Attachments.UpdateAttachment(ctx, missing) }); !errors.Is(err, ops.ErrNotFound) {
		t.Errorf("UpdateAttachment of an id not there: %v, want ops.ErrNotFound", err)
	}
}

func attachmentPages(t *testing.T, s Subject) {
	ctx := context.Background()
	tk := newTask(t, 1, domain.Input{})
	a, b, c := fileOn(tk.ID, sumA, 3), fileOn(tk.ID, "00"+sumA[2:], 3), fileOn(tk.ID, "11"+sumA[2:], 3)
	b.CreatedAt, c.CreatedAt = at.Add(1000), at.Add(2000)
	b.Kind, b.Role, b.SHA256, b.SizeBytes = domain.AttachmentLink, domain.RoleEvidence, nil, nil
	attach(t, s, []domain.Task{tk}, c, b, a)
	removed := at.Add(3000)
	c.RemovedAt, c.RemovedBy = &removed, new(domain.OwnerActorID())
	if err := unit(t, s, func(ctx context.Context) error { return s.Attachments.UpdateAttachment(ctx, c) }); err != nil {
		t.Fatalf("UpdateAttachment: %v", err)
	}
	ids := func(q ops.AttachmentQuery) []uuid.UUID {
		t.Helper()
		got, err := s.Attachments.ListAttachments(ctx, q)
		if err != nil {
			t.Fatalf("ListAttachments(%+v): %v", q, err)
		}
		out := []uuid.UUID{}
		for _, g := range got {
			out = append(out, g.ID)
		}
		return out
	}
	for _, c := range []struct {
		name string
		q    ops.AttachmentQuery
		want []uuid.UUID
	}{
		{"not removed", ops.AttachmentQuery{Task: tk.ID, Limit: 10}, []uuid.UUID{a.ID, b.ID}},
		{"with removed", ops.AttachmentQuery{Task: tk.ID, Removed: true, Limit: 10}, []uuid.UUID{a.ID, b.ID, c.ID}},
		{"of a kind", ops.AttachmentQuery{Task: tk.ID, Kind: new(domain.AttachmentFile), Removed: true, Limit: 10}, []uuid.UUID{a.ID, c.ID}},
		{"of a role", ops.AttachmentQuery{Task: tk.ID, Role: new(domain.RoleEvidence), Limit: 10}, []uuid.UUID{b.ID}},
		{"after", ops.AttachmentQuery{Task: tk.ID, Removed: true, After: &a, Limit: 10}, []uuid.UUID{b.ID, c.ID}},
		{"limit", ops.AttachmentQuery{Task: tk.ID, Removed: true, Limit: 1}, []uuid.UUID{a.ID}},
	} {
		if got := ids(c.q); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// attachmentFullPage: a task with one attachment more than the largest page gives that one too when
// the core asks for a page and one more, which is how attachment.list knows that more follow.
func attachmentFullPage(t *testing.T, s Subject) {
	tk := newTask(t, 1, domain.Input{})
	all := make([]domain.Attachment, domain.PageMax+1)
	for i := range all {
		all[i] = domain.Attachment{
			ID: uuid.Must(uuid.NewV7()), TaskID: tk.ID, Kind: domain.AttachmentLink, Role: domain.RoleContext,
			URL: new("https://example.com/spec"), AddedBy: domain.OwnerActorID(), CreatedAt: at,
		}
	}
	attach(t, s, []domain.Task{tk}, all...)
	got, err := s.Attachments.ListAttachments(context.Background(), ops.AttachmentQuery{Task: tk.ID, Limit: domain.PageMax + 1})
	if err != nil || !reflect.DeepEqual(got, all) {
		t.Errorf("ListAttachments: %d %v, want all %d in order", len(got), err, len(all))
	}
}

// blobSizes cross the chunk sizes a store is likely to use (64 KiB to 1 MiB) and their edges.
var blobSizes = []int{0, 1, 255, 64<<10 + 1, 256<<10 - 1, 256 << 10, 256<<10 + 1, 3<<20 + 7} //nolint:gochecknoglobals // a read-only list of blob sizes the suite walks

func patterned(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/251)
	}
	return b
}

func readBlob(t *testing.T, s Subject, id uuid.UUID) []byte {
	t.Helper()
	r, err := s.Blobs.OpenBlob(context.Background(), id)
	if err != nil {
		t.Fatalf("OpenBlob: %v", err)
	}
	defer func() { _ = r.Close() }()
	// A small buffer, so a reader that hands out whole chunks is read in many pieces.
	got, err := io.ReadAll(iotest.OneByteReader(io.LimitReader(r, 1<<10)))
	if err != nil {
		t.Fatalf("reading the blob: %v", err)
	}
	rest, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("reading the blob: %v", err)
	}
	return append(got, rest...)
}

func blobRoundTrip(t *testing.T, s Subject) {
	for _, size := range blobSizes {
		want := patterned(size)
		id := uuid.Must(uuid.NewV7())
		var n int64
		err := unit(t, s, func(ctx context.Context) error {
			var err error
			n, err = s.Blobs.PutBlob(ctx, id, iotest.HalfReader(bytes.NewReader(want)))
			return err
		})
		if err != nil {
			t.Fatalf("PutBlob(%d bytes): %v", size, err)
		}
		if n != int64(size) {
			t.Errorf("PutBlob(%d bytes) says it stored %d", size, n)
		}
		if got := readBlob(t, s, id); !bytes.Equal(got, want) {
			t.Errorf("blob of %d bytes read back as %d bytes, not the same", size, len(got))
		}
	}
}

func blobMissing(t *testing.T, s Subject) {
	if got := readBlob(t, s, uuid.Must(uuid.NewV7())); len(got) != 0 {
		t.Errorf("a blob never stored read back %d bytes", len(got))
	}
}

func blobRollsBack(t *testing.T, s Subject) {
	id := uuid.Must(uuid.NewV7())
	err := unit(t, s, func(ctx context.Context) error {
		if _, err := s.Blobs.PutBlob(ctx, id, bytes.NewReader(patterned(300<<10))); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("Do: want the function's error, got %v", err)
	}
	if got := readBlob(t, s, id); len(got) != 0 {
		t.Errorf("a failed unit's blob survived with %d bytes (rule OP-3)", len(got))
	}
}

func blobReaderError(t *testing.T, s Subject) {
	errRead := errors.New("storetest: the body broke")
	id := uuid.Must(uuid.NewV7())
	body := io.MultiReader(bytes.NewReader(patterned(300<<10)), iotest.ErrReader(errRead))
	err := unit(t, s, func(ctx context.Context) error {
		_, err := s.Blobs.PutBlob(ctx, id, body)
		return err
	})
	if !errors.Is(err, errRead) {
		t.Fatalf("PutBlob: want the reader's error, got %v", err)
	}
	if got := readBlob(t, s, id); len(got) != 0 {
		t.Errorf("a blob whose reader failed kept %d bytes", len(got))
	}
}

func blobTwice(t *testing.T, s Subject) {
	id := uuid.Must(uuid.NewV7())
	put := func(ctx context.Context) error {
		_, err := s.Blobs.PutBlob(ctx, id, bytes.NewReader(patterned(10)))
		return err
	}
	if err := unit(t, s, put); err != nil {
		t.Fatalf("PutBlob: %v", err)
	}
	if err := unit(t, s, put); err == nil {
		t.Error("a second blob under one id was stored")
	}
}
