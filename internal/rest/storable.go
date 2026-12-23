package rest

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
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

// textBody refuses a JSON body that decoding would change without a word, to U+FFFD: one that is
// not UTF-8, or that writes half of a surrogate pair. A read takes no body, and another content type is its
// route's to refuse.
func textBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); r.Method == http.MethodGet || mt != "application/json" {
			next.ServeHTTP(w, r)
			return
		}
		b, err := io.ReadAll(r.Body)
		// the value the handlers decode: they leave what follows it alone
		var value json.RawMessage
		decoded := json.NewDecoder(bytes.NewReader(b)).Decode(&value) == nil
		switch {
		case transport.TooLarge(err):
			fail(w, r, err)
		case err != nil:
			badParameter(w, r, "", domain.FieldWrongType, "The body could not be read.")
		case !utf8.Valid(b):
			badParameter(w, r, "", domain.FieldMalformed, "The body must be UTF-8.")
		case decoded && domain.ChangedByDecoding(value): // a NUL is the core's to refuse
			fail(w, r, &domain.RefusalError{
				Code: domain.CodeValidationFailed, Detail: "the input holds text that cannot be stored",
				Fields: []domain.FieldProblem{{
					Field: domain.UnstorableMember(value, domain.ChangedByDecoding), Code: domain.FieldMalformed, Problem: "must hold no half of a surrogate pair",
				}},
			})
		default:
			r.Body = io.NopCloser(bytes.NewReader(b))
			next.ServeHTTP(w, r)
		}
	})
}

func badText(w http.ResponseWriter, r *http.Request, field, what string) {
	badParameter(w, r, field, domain.FieldMalformed, what+" must hold no NUL character and be UTF-8.")
}
