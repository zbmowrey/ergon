package rest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zbmowrey/ergon/internal/rest"
)

// An answer that does not encode is a bug in Ergon's own types, so it panics rather than send a
// half-written body.
func TestAnAnswerThatDoesNotEncodePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("writeJSON wrote a value JSON cannot encode")
		}
	}()
	rest.WriteJSON(httptest.NewRecorder(), http.StatusOK, make(chan int))
}
