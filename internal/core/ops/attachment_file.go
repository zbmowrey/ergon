package ops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpAttachmentUpload stores a file on a task (P-11; 02#9, 04#9, 05#10).
const OpAttachmentUpload = "attachment.upload"

// sniffLen is how many first bytes the media type is read from (the standard library's 512).
const sniffLen = 512

// AttachmentUpload is what attachment.upload takes: the task by id or key, the file's fields,
// the event's reason, and the bytes. Body is read once, as a stream, and is no part of an
// idempotency key's fingerprint: the declared size and digest stand in for it (W3-05b).
type AttachmentUpload struct {
	Task   string           `json:"task"`
	File   domain.FileInput `json:"file"`
	Reason *string          `json:"reason,omitempty"`
	Body   io.Reader        `json:"-"`
}

// AttachmentUploaded is attachment.upload's answer: the file as stored, the task it is on, and
// whether it was the task's file with the same checksum already (AT-2), stored once.
type AttachmentUploaded struct {
	Attachment   domain.Attachment `json:"attachment"`
	Task         domain.Task       `json:"task"`
	Deduplicated bool              `json:"deduplicated"`
}

// errUploadAgain ends an upload whose unit of work runs a second time: its bytes were read.
var errUploadAgain = errors.New("ops: the upload ran again after its bytes were read; send the file again")

// duplicateFileError rolls back an upload whose checksum the task holds already (01#8, AT-2), so
// none of its chunks stay, and carries the first file to answer with.
type duplicateFileError struct {
	file domain.Attachment
	task domain.Task
}

func (d *duplicateFileError) Error() string { return "ops: the task holds this file already" }

// UploadAttachment stores a file on a task (P-11): the bytes as they arrive, in chunks, with
// their size, checksum and media type (02#9), then the attachment row and its event, all in one
// unit (OP-3). The task is locked only after the bytes are in (01#8). A file over AT-1's limit,
// or a body that ends before the length it declared, stores nothing.
func (c *Core) UploadAttachment(ctx context.Context, caller domain.Caller, in AttachmentUpload) (AttachmentUploaded, error) {
	body := &onceReader{r: in.Body}
	out, err := write(ctx, c, caller, writeOp[AttachmentUpload, *AttachmentUploaded]{
		op: OpAttachmentUpload, in: in, validate: checkUpload, body: c.uploadAttachment(caller.ActorID, body),
	})
	if dup, ok := errors.AsType[*duplicateFileError](err); ok {
		return AttachmentUploaded{Attachment: dup.file, Task: dup.task, Deduplicated: true}, nil
	}
	if err != nil {
		return AttachmentUploaded{}, err
	}
	return *out, nil
}

func checkUpload(in AttachmentUpload) error {
	if in.Body == nil {
		return errors.New("ops: attachment.upload was given no body")
	}
	if err := domain.CheckFile(in.File); err != nil {
		return err
	}
	return domain.CheckReason(in.Reason)
}

func (c *Core) uploadAttachment(by uuid.UUID, body *onceReader) func(context.Context, AttachmentUpload, time.Time) (*AttachmentUploaded, []effect, error) {
	return func(ctx context.Context, in AttachmentUpload, now time.Time) (*AttachmentUploaded, []effect, error) {
		t, f, err := c.receiveFile(ctx, in, body)
		if err != nil {
			return nil, nil, err
		}
		a := domain.NewFile(t.ID, by, in.File, f, now)
		if err = c.ports.Attachments.InsertAttachment(ctx, a); err != nil {
			return nil, nil, err
		}
		t.LastActivityAt = now // a row on the task: its version stays (W2-32c)
		if err = c.ports.Tasks.UpdateTask(ctx, t); err != nil {
			return nil, nil, err
		}
		e := &domain.Event{Action: OpAttachmentUpload, Entity: domain.EntityAttachment, EntityID: a.ID, Changes: domain.AttachmentChanges(a), Reason: in.Reason}
		out := &AttachmentUploaded{Attachment: a, Task: t}
		return out, []effect{{event: e, task: &out.Task}}, nil
	}
}

// receiveFile takes the bytes for the task, then locks it (01#8): its room for one more attachment
// and the instance's for the bytes are checked, and a checksum the task holds already ends the
// unit with that file (AT-2).
func (c *Core) receiveFile(ctx context.Context, in AttachmentUpload, body *onceReader) (domain.Task, domain.StoredFile, error) {
	if body.read {
		return domain.Task{}, domain.StoredFile{}, errUploadAgain
	}
	t, err := c.task(ctx, in.Task)
	if err == nil {
		err = c.roomOnTask(ctx, t.ID)
	}
	var f domain.StoredFile
	if err == nil {
		f, err = c.storeBytes(ctx, c.ports.IDs.New(), in.File, body)
	}
	if err == nil {
		err = c.roomInInstance(ctx, f.Size)
	}
	if err == nil {
		t, err = c.taskForUpdate(ctx, t.ID.String())
	}
	if err != nil {
		return domain.Task{}, domain.StoredFile{}, err
	}
	first, err := c.ports.Attachments.TaskFile(ctx, t.ID, f.SHA256)
	switch {
	case err == nil:
		return domain.Task{}, domain.StoredFile{}, &duplicateFileError{file: first, task: t}
	case !errors.Is(err, ErrNotFound):
		return domain.Task{}, domain.StoredFile{}, err
	}
	return t, f, nil
}

// storeBytes streams the body into the blob of id, counting, hashing and keeping its first
// bytes as they pass, and checks them against AT-1's limit and what the caller declared.
func (c *Core) storeBytes(ctx context.Context, id uuid.UUID, in domain.FileInput, body io.Reader) (domain.StoredFile, error) {
	h, head := sha256.New(), &headBytes{}
	n, err := c.ports.Blobs.PutBlob(ctx, id, io.TeeReader(io.LimitReader(body, domain.FileMax+1), io.MultiWriter(h, head)))
	switch {
	case err != nil:
		return domain.StoredFile{}, err
	case n > domain.FileMax:
		return domain.StoredFile{}, domain.FileTooLarge()
	case in.Size >= 0 && n != in.Size:
		return domain.StoredFile{}, fileProblem("size", fmt.Sprintf("the body held %d bytes, not the %d it declared: the upload was cut off; send it again", n, in.Size))
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if in.Digest != nil && *in.Digest != sum {
		return domain.StoredFile{}, fileProblem("digest", "does not match the bytes received (sha-256 "+sum+")")
	}
	return domain.StoredFile{ID: id, MediaType: c.ports.Media.MediaType(head.b), Size: n, SHA256: sum}, nil
}

func fileProblem(field, problem string) error {
	return &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the file is not valid", Fields: []domain.FieldProblem{{Field: field, Code: domain.FieldMalformed, Problem: problem}}}
}

// roomInInstance refuses a file that would take the instance's stored file bytes over the
// setting attachments.max_total_bytes (AR-09).
func (c *Core) roomInInstance(ctx context.Context, size int64) error {
	most, err := c.intSetting(ctx, domain.LimitFilesTotal)
	if err != nil {
		return err
	}
	held, err := c.ports.Attachments.FileBytes(ctx)
	if err != nil || held+size <= most {
		return err
	}
	return &domain.RefusalError{Code: domain.CodeLimitExceeded, Detail: "the instance's stored files would pass their total", Limit: domain.LimitFilesTotal, Max: most}
}

// intSetting is an integer setting's value: as set, else its default (02#18).
func (c *Core) intSetting(ctx context.Context, key string) (int64, error) {
	raw, err := c.ports.Settings.Setting(ctx, key)
	if errors.Is(err, ErrNotFound) {
		for _, d := range domain.Settings() {
			if d.Key == key {
				raw, err = json.Marshal(d.Default)
			}
		}
	}
	if err != nil {
		return 0, err
	}
	var v int64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, fmt.Errorf("ops: setting %s is not an integer: %w", key, err)
	}
	return v, nil
}

// onceReader notes that its reader was read from, so a second run of the unit can tell.
type onceReader struct {
	r    io.Reader
	read bool
}

func (o *onceReader) Read(p []byte) (int, error) {
	o.read = true
	return o.r.Read(p)
}

// headBytes keeps the first sniffLen bytes written to it.
type headBytes struct{ b []byte }

func (h *headBytes) Write(p []byte) (int, error) {
	if room := sniffLen - len(h.b); room > 0 {
		h.b = append(h.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}
