package taskpage

import (
	"errors"
	"io"
	"net/http"
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/zbmowrey/ergon/handlers/frame"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// filePath is the dashboard's address of a stored file's bytes.
func filePath(id string) string { return "/attachments/" + id + "/content" }

// File streams a stored file to the signed-in user (01#9.3 item 6): attachment.download, under
// headers that keep the browser from running it. Those headers guard a page the browser loads, not
// bytes a script reads: Inertia's client writes an answer it does not know into Ergon's own page,
// and signing in sends it to the address the guest asked for. So an Inertia visit gets no bytes, only
// word to load the address as a page.
func File(r *web.Request) *web.Response {
	if r.Header.Get("X-Inertia") != "" {
		return inertia.Location(filePath(url.PathEscape(r.PathValue("attachment"))))
	}
	got, err := services.From(r).Core.DownloadAttachment(r.Context(), frame.Caller(r), r.PathValue("attachment"))
	if err != nil {
		return noFile(err)
	}
	res := web.Stream(func(w io.Writer) error {
		defer got.Body.Close() //nolint:errcheck // a reader of chunk rows: closing it frees nothing that can fail
		_, cerr := io.Copy(w, got.Body)
		return cerr
	})
	for k, v := range services.FileHeaders(got.Attachment) {
		res.WithHeader(k, v)
	}
	return res
}

// noFile answers a file that cannot be sent: 404 for no such file, and for an attachment that only
// points somewhere; 403 for a user who may not read it; 410 for one whose bytes were redacted.
func noFile(err error) *web.Response {
	if errors.Is(err, ops.ErrRedacted) {
		return web.Abort(http.StatusGone)
	}
	if refusal, ok := domain.RefusalOf(err); ok {
		if refusal.Code == domain.CodeForbidden {
			return web.Abort(http.StatusForbidden)
		}
		return web.Abort(http.StatusNotFound)
	}
	return web.Fail(err)
}
