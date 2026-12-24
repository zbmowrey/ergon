package feature_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The server may close the connection behind a body it did not read, so the answer says so: a
// client that kept the connection would lose its next request.
func TestAnAnswerBeforeTheBodyIsReadClosesTheConnection(t *testing.T) {
	client := surfaces(t)
	long := `{"title":"` + strings.Repeat("x", 300<<10) + `"}`
	for _, c := range []struct {
		name, body, want string
		status           int
		authed           bool
	}{
		{"no body", "", "", http.StatusUnauthorized, false},
		{"a short body, not read", "{}", "close", http.StatusUnauthorized, false},
		{"a long body, not read", long, "close", http.StatusUnauthorized, false},
		{"a short body, read", `{"title":""}`, "", http.StatusUnprocessableEntity, true},
		{"a long body, read", long, "", http.StatusUnprocessableEntity, true},
	} {
		from := client
		if c.authed {
			from = keyed(authed(client))
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		res := from.Do(req)
		if got := res.Header.Get("Connection"); res.Status != c.status || got != c.want {
			t.Errorf("%s: got %d with Connection %q, want %d with %q", c.name, res.Status, got, c.status, c.want)
		}
	}
}
