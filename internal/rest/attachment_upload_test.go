package rest_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAttachmentUploadTakesTheRawBody: the file is the body (04#9): 201 when new, 200 when the
// task holds it already (AT-2); a Repr-Digest is checked; a body of unknown length is refused.
func TestAttachmentUploadTakesTheRawBody(t *testing.T) {
	a := newAPI(t)
	a.do(http.MethodPost, "/api/v1/tasks", "application/json", strings.NewReader(`{"title":"One"}`))
	send := func(body, query, digest string, length int64) *reply {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/ERG-1/attachments/upload?"+query, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer t")
		req.ContentLength = length
		if digest != "" {
			req.Header.Set("Repr-Digest", digest)
		}
		keyWrite(req)
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		return replyOf(t, rec)
	}
	sum := sha256.Sum256([]byte("hello"))
	good := "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
	for _, c := range []struct {
		what, body, query, digest string
		length                    int64
		status                    int
	}{
		{"a new file", "hello", "file_name=a.txt&role=evidence&title=A&description=Why&reason=test", good, 5, http.StatusCreated},
		{"the same file", "hello", "file_name=b.txt", "", 5, http.StatusOK},
		{"another digest", "other", "file_name=c.txt", good, 5, http.StatusUnprocessableEntity},
		{"a digest of no form", "other", "file_name=c.txt", "sha-256=:nope:", 5, http.StatusBadRequest},
		{"no length", "other", "file_name=c.txt", "", -1, http.StatusBadRequest},
	} {
		if res := send(c.body, c.query, c.digest, c.length); res.StatusCode != c.status {
			t.Errorf("%s: %d %s, want %d", c.what, res.StatusCode, res.Body, c.status)
		}
	}
}
