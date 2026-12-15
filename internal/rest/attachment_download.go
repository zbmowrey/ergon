package rest

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// attachmentDownload is GET /attachments/{attachment}/content (04#9, AT-3): the file's bytes,
// streamed a chunk at a time, under headers that keep a browser from running them.
func (a *api) attachmentDownload(w http.ResponseWriter, r *http.Request) {
	got, err := a.core.DownloadAttachment(r.Context(), transport.Caller(r, domain.SurfaceAPI), r.PathValue("attachment"))
	if err != nil {
		fail(w, r, err)
		return
	}
	defer got.Body.Close() //nolint:errcheck // a reader of chunk rows: closing it frees nothing that can fail
	for k, v := range downloadHeaders(got.Attachment) {
		w.Header().Set(k, v)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, got.Body) // the status is sent: a failure now ends the body short of its Content-Length
}

// downloadHeaders are 04#9's: the detected type, the length, the checksum as the ETag (the bytes
// never change), no sniffing, a sandbox, a long private cache, and inline only for a few types.
func downloadHeaders(f domain.Attachment) map[string]string {
	disposition := "attachment"
	if transport.Inline(*f.MediaType) {
		disposition = "inline"
	}
	named := mime.FormatMediaType(disposition, map[string]string{"filename": *f.FileName}) // never "": the type and parameter are fixed tokens; an unusual name is encoded (RFC 2231)
	return map[string]string{
		"Content-Type": *f.MediaType, "Content-Length": strconv.FormatInt(*f.SizeBytes, 10), "ETag": `"` + *f.SHA256 + `"`,
		"X-Content-Type-Options": "nosniff", "Content-Security-Policy": "sandbox",
		"Cache-Control": "private, max-age=31536000, immutable", "Content-Disposition": named,
	}
}
