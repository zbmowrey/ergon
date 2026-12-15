package ops_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's attachment.upload (TS-2, W3-05): a small file on a filed task or one that is not
// there, with a good name or none. An accepted file writes one event on its task and leaves the
// version; a file the task holds already (AT-2) is answered with the first and writes nothing.
func (m *model) attachmentUpload(rt *rapid.T) {
	c := caller(rt)
	body := rapid.SampledFrom([]string{"", "a", "a log\n", strings.Repeat("x", 600)}).Draw(rt, "body")
	in := ops.AttachmentUpload{Task: "ERG-404", File: domain.FileInput{FileName: rapid.SampledFrom([]string{"a.txt", " ", "a\nb"}).Draw(rt, "name"), Size: int64(len(body))}, Body: strings.NewReader(body)}
	i := -1
	if len(m.tasks) > 0 && !sometimes(rt, 8, "an unknown task") {
		i = rapid.IntRange(0, len(m.tasks)-1).Draw(rt, "task")
		in.Task = m.tasks[i].Key
	}
	code := m.admits(rt, c, domain.CapProduce)
	if code == "" {
		code = codeOf(domain.CheckFile(in.File))
	}
	if code == "" && i < 0 {
		code = domain.CodeNotFound
	}
	before := m.written()
	got, err := m.h.UploadAttachment(context.Background(), c, in)
	if code != "" {
		refusedWith(rt, "attachment.upload", err, code)
		m.nothingWritten(rt, before, "a refused attachment.upload")
		return
	}
	sum := sha256.Sum256([]byte(body))
	first := m.fileOn(m.tasks[i].ID, hex.EncodeToString(sum[:]))
	switch {
	case err != nil:
		rt.Fatalf("attachment.upload of %q was refused: %v", body, err)
	case got.Deduplicated != (first != nil) || (first != nil && got.Attachment.ID != first.ID):
		rt.Fatalf("attachment.upload of %q answered deduplicated %v, %s; the model holds %v", body, got.Deduplicated, got.Attachment.ID, first)
	case first != nil:
		m.nothingWritten(rt, before, "a duplicate attachment.upload")
		return
	case *got.Attachment.SizeBytes != int64(len(body)) || *got.Attachment.SHA256 != hex.EncodeToString(sum[:]) || got.Attachment.AddedBy != c.ActorID:
		rt.Fatalf("attachment.upload of %q answered %+v", body, got.Attachment)
	}
	m.attached(rt, before, i, ops.AttachmentAdded{Attachment: got.Attachment, Task: got.Task})
	m.events[len(m.events)-1].action = ops.OpAttachmentUpload
	m.attachments = append(m.attachments, got.Attachment)
}

// fileOn is the model's file on task with the checksum, or nil.
func (m *model) fileOn(task [16]byte, sum string) *domain.Attachment {
	for _, a := range m.attachments {
		if a.TaskID == task && a.SHA256 != nil && *a.SHA256 == sum {
			return &a
		}
	}
	return nil
}
