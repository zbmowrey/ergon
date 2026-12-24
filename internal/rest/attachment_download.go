package rest

import (
	"io"
	"net/http"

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
	for k, v := range transport.FileHeaders(got.Attachment) {
		w.Header().Set(k, v)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, got.Body) // the status is sent: a failure now ends the body short of its Content-Length
}
