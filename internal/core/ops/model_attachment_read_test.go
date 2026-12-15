package ops_test

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"reflect"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// The model's attachment.get and attachment.list (TS-2, W3-05): each answers from the attachments
// the model holds, and writes nothing.

// attachmentGet reads one of the model's attachments by its id, or an id that is none.
func (m *model) attachmentGet(rt *rapid.T) {
	c := caller(rt)
	ref, want := "nope", (*domain.Attachment)(nil)
	if len(m.attachments) > 0 && !sometimes(rt, 6, "an unknown attachment") {
		a := rapid.SampledFrom(m.attachments).Draw(rt, "attachment")
		ref, want = a.ID.String(), &a
	} else if sometimes(rt, 2, "an id") {
		ref = harness.CountingID(99999).String()
	}
	before := m.written()
	got, err := m.h.GetAttachment(context.Background(), c, ref)
	m.nothingWritten(rt, before, "attachment.get")
	switch code := m.admits(rt, c, domain.CapRead); {
	case code != "":
		refusedWith(rt, "attachment.get", err, code)
	case want == nil:
		refusedWith(rt, "attachment.get "+ref, err, domain.CodeNotFound)
	case err != nil || !reflect.DeepEqual(got, *want):
		rt.Fatalf("attachment.get %s answered %+v (error %v); want %+v", ref, got, err, *want)
	}
}

// attachmentList reads a page of a filed task's attachments, or of one that is not there, of a
// kind or of all.
func (m *model) attachmentList(rt *rapid.T) {
	c := caller(rt)
	in := ops.AttachmentList{Task: "ERG-404", Limit: rapid.IntRange(0, 3).Draw(rt, "limit")}
	i := -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	if sometimes(rt, 3, "a kind") {
		in.Kind = new(rapid.SampledFrom([]string{domain.AttachmentLink, domain.AttachmentPath, "diary"}).Draw(rt, "kind"))
	}
	before := m.written()
	page, err := m.h.ListAttachments(context.Background(), c, in)
	m.nothingWritten(rt, before, "attachment.list")
	switch code := m.admits(rt, c, domain.CapRead); {
	case code != "":
		refusedWith(rt, "attachment.list", err, code)
		return
	case in.Kind != nil && !domain.AttachmentKindValid(*in.Kind):
		refusedWith(rt, "attachment.list", err, domain.CodeValidationFailed)
		return
	case i < 0:
		refusedWith(rt, "attachment.list", err, domain.CodeNotFound)
		return
	}
	want := m.attachmentsOf(m.tasks[i].ID, in.Kind)
	limit := cmp.Or(in.Limit, ops.PageDefault)
	if err != nil || page.More != (len(want) > limit) || !reflect.DeepEqual(page.Attachments, want[:min(len(want), limit)]) {
		rt.Fatalf("attachment.list %+v answered %+v (error %v); the model holds %+v", in, page, err, want)
	}
}

// attachmentDownload opens one of the model's attachments, or an id that is none: a file's bytes
// are those it was uploaded with (their size and checksum), a removed one's for admin only; a
// pointer has none (AT-3).
func (m *model) attachmentDownload(rt *rapid.T) {
	c := caller(rt)
	ref, want := "nope", (*domain.Attachment)(nil)
	if len(m.attachments) > 0 && !sometimes(rt, 6, "an unknown attachment") {
		a := rapid.SampledFrom(m.attachments).Draw(rt, "attachment")
		ref, want = a.ID.String(), &a
	}
	before := m.written()
	got, err := m.h.DownloadAttachment(context.Background(), c, ref)
	var body []byte
	if err == nil {
		body, err = io.ReadAll(got.Body)
		_ = got.Body.Close()
	}
	m.nothingWritten(rt, before, "attachment.download")
	sum := sha256.Sum256(body)
	switch code := m.admits(rt, c, domain.CapRead); {
	case code != "":
		refusedWith(rt, "attachment.download", err, code)
	case want == nil:
		refusedWith(rt, "attachment.download "+ref, err, domain.CodeNotFound)
	case want.Kind != domain.AttachmentFile:
		refusedWith(rt, "attachment.download of a "+want.Kind, err, domain.CodeValidationFailed)
	case want.RemovedAt != nil && m.admits(rt, c, domain.CapAdmin) != "":
		refusedWith(rt, "attachment.download of a removed file", err, domain.CodeForbidden)
	case want.RedactedAt != nil:
		if !errors.Is(err, ops.ErrRedacted) {
			rt.Fatalf("attachment.download of a redacted file: %v; want ops.ErrRedacted", err)
		}
	case err != nil || int64(len(body)) != *want.SizeBytes || hex.EncodeToString(sum[:]) != *want.SHA256:
		rt.Fatalf("attachment.download %s read %d bytes (error %v); want %+v", ref, len(body), err, *want)
	}
}

// attachmentsOf are the model's attachments on task not removed, of kind (all when nil), in the
// order added.
func (m *model) attachmentsOf(task [16]byte, kind *string) []domain.Attachment {
	out := []domain.Attachment{}
	for _, a := range m.attachments {
		if a.TaskID == task && (kind == nil || *kind == a.Kind) && a.RemovedAt == nil {
			out = append(out, a)
		}
	}
	return out
}
