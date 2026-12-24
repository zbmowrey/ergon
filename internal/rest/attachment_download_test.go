package rest_test

import (
	"net/http"
	"strings"
	"testing"
)

// TestAttachmentDownloadStreamsTheBytes: a file's bytes come back with 04#9's headers, inline only
// for the listed types; a pointer has no bytes, and an unknown id is not found.
func TestAttachmentDownloadStreamsTheBytes(t *testing.T) {
	a := asOwner(t)
	a.do(http.MethodPost, "/api/v1/tasks", "application/json", strings.NewReader(`{"title":"One"}`))
	for _, c := range []struct{ name, body, disposition string }{
		{"notes.txt", "plain words", `inline; filename=notes.txt`},
		{"page.html", "<!doctype html><p>hi", `attachment; filename=page.html`},
	} {
		up := decode(t, a.do(http.MethodPost, "/api/v1/tasks/ERG-1/attachments/upload?file_name="+c.name, "", strings.NewReader(c.body)))
		res := a.do(http.MethodGet, "/api/v1/attachments/"+up["id"].(string)+"/content", "", nil) //nolint:forcetypeassert // the test reads its own answer
		h := res.Header
		if res.StatusCode != http.StatusOK || string(res.Body) != c.body || h.Get("Content-Disposition") != c.disposition {
			t.Errorf("%s: %d %q, disposition %q", c.name, res.StatusCode, res.Body, h.Get("Content-Disposition"))
		}
		if h.Get("ETag") != `"`+up["sha256"].(string)+`"` || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "default-src 'none'; style-src 'unsafe-inline'; sandbox" || //nolint:forcetypeassert // as above
			h.Get("Cache-Control") != "private, max-age=31536000, immutable" || h.Get("Content-Type") != up["media_type"] {
			t.Errorf("%s: headers %v", c.name, h)
		}
	}
	link := decode(t, a.do(http.MethodPost, "/api/v1/tasks/ERG-1/attachments", "application/json", strings.NewReader(`{"kind":"link","url":"https://example.test/a"}`)))
	for path, status := range map[string]int{
		"/api/v1/attachments/" + link["id"].(string) + "/content": http.StatusUnprocessableEntity, //nolint:forcetypeassert // as above
		"/api/v1/attachments/ERG-1/content":                       http.StatusNotFound,
	} {
		if res := a.do(http.MethodGet, path, "", nil); res.StatusCode != status {
			t.Errorf("%s: %d %s, want %d", path, res.StatusCode, res.Body, status)
		}
	}
}
