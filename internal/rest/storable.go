package rest

import (
	"bytes"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// storable refuses with 400 invalid_parameter a request whose path, query or Idempotency-Key holds
// a NUL character or bytes that are not UTF-8, which the store would answer with an error.
func storable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, found := transport.UnstorableParam(r.URL.Query())
		switch {
		case transport.Unstorable(r.URL.Path):
			badText(w, r, "", "The path")
		case found && utf8.ValidString(name):
			badText(w, r, name, name)
		case found:
			badText(w, r, "", "A parameter's name")
		case transport.Unstorable(r.Header.Get(transport.IdempotencyKeyHeader)):
			badText(w, r, transport.IdempotencyKeyHeader, transport.IdempotencyKeyHeader)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// textBody refuses a JSON body that is not UTF-8, which decoding would otherwise change without
// a word, each bad byte to U+FFFD.
func textBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		switch {
		case transport.TooLarge(err):
			fail(w, r, err)
		case err != nil:
			badParameter(w, r, "", domain.FieldWrongType, "The body could not be read.")
		case !utf8.Valid(b):
			badText(w, r, "", "The body")
		default:
			r.Body = io.NopCloser(bytes.NewReader(b))
			next.ServeHTTP(w, r)
		}
	})
}

func badText(w http.ResponseWriter, r *http.Request, field, what string) {
	badParameter(w, r, field, domain.FieldMalformed, what+" must hold no NUL character and be UTF-8.")
}
