package rest

import (
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// attachmentUpload is POST /tasks/{task}/attachments/upload?file_name=&role=&title=&description=&reason=
// (04#9): the body is the file's bytes, read as a stream, with Content-Length required; its
// Content-Type is ignored. An optional Repr-Digest (RFC 9530) is checked against the bytes. It
// answers 201 with the file, or 200 with the task's file of the same checksum (AT-2).
func (a *api) attachmentUpload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if r.ContentLength < 0 {
		badParameter(w, r, "Content-Length", domain.FieldRequired, "An upload needs a Content-Length: send the file as one body of known length.")
		return
	}
	in := ops.AttachmentUpload{Task: r.PathValue("task"), File: domain.FileInput{FileName: q.Get("file_name"), Size: r.ContentLength}, Body: r.Body}
	for name, into := range map[string]**string{"role": &in.File.Role, "title": &in.File.Title, "description": &in.File.Description, argReason: &in.Reason} {
		if q.Has(name) {
			*into = new(q.Get(name))
		}
	}
	if d := r.Header.Get("Repr-Digest"); d != "" {
		sum, ok := reprDigest(d)
		if !ok {
			badParameter(w, r, "Repr-Digest", domain.FieldMalformed, "Repr-Digest must be sha-256=:<base64 of the SHA-256>: (RFC 9530).")
			return
		}
		in.File.Digest = &sum
	}
	got, err := a.core.UploadAttachment(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	status := http.StatusCreated
	if got.Deduplicated {
		status = http.StatusOK
	}
	writeJSON(w, status, transport.AttachmentJSON(got.Attachment))
}

const argReason = "reason"

// reprDigest reads the sha-256 member of a Repr-Digest field as lower-case hex.
func reprDigest(field string) (string, bool) {
	for item := range strings.SplitSeq(field, ",") {
		name, value, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok || !strings.EqualFold(name, "sha-256") {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(strings.Trim(value, ":"))
		if err != nil || len(b) != 32 {
			return "", false
		}
		return hex.EncodeToString(b), true
	}
	return "", false
}
