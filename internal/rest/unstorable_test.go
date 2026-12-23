package rest_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/transport"
)

// Text no store can hold, a NUL character or bytes that are not UTF-8, gets a 4xx wherever REST
// takes it in, never a server error (ERG-1770).
func TestRESTRefusesUnstorableText(t *testing.T) {
	badByte, nul := "a"+string([]byte{0xff})+"b", "a"+string(rune(92))+"u0000b"
	a := newAPI(t)
	send := func(method, path, body string) *reply {
		return a.do(method, path, "application/json", strings.NewReader(body))
	}
	if res := send("POST", "/api/v1/tasks", `{"title":"t"}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("seed: %d %s", res.StatusCode, res.Body)
	}
	for _, c := range []struct {
		name, method, path, body string
		status                   int
	}{
		{"comment NUL", "POST", "/api/v1/tasks/ERG-1/comments", `{"body":"` + nul + `"}`, 422},
		{"comment bad bytes", "POST", "/api/v1/tasks/ERG-1/comments", `{"body":"` + badByte + `"}`, 400},
		{"custom value NUL", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":"` + nul + `"}}`, 422},
		{"custom key NUL", "POST", "/api/v1/tasks", `{"title":"t","custom":{"` + nul + `":1}}`, 422},
		{"custom nested NUL", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":[{"j":"` + nul + `"}]}}`, 422},
		{"custom value bad bytes", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":"` + badByte + `"}}`, 400},
		{"custom key bad bytes", "POST", "/api/v1/tasks", `{"title":"t","custom":{"` + badByte + `":1}}`, 400},
		{"custom NUL behind a second member", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":"` + nul + `","k":"ok"}}`, 422},
		{"custom lone surrogate", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":"` + string(rune(92)) + `ud800"}}`, 422},
		{"custom lone surrogate key", "POST", "/api/v1/tasks", `{"title":"t","custom":{"` + string(rune(92)) + `udc00":1}}`, 422},
		{"title lone surrogate", "POST", "/api/v1/tasks", `{"title":"a` + string(rune(92)) + `ud800"}`, 422},
		{"lone surrogate before a tail", "POST", "/api/v1/tasks", `{"title":"a` + string(rune(92)) + `ud800"} x`, 422},
		{"comment lone surrogate", "POST", "/api/v1/tasks/ERG-1/comments", `{"body":"` + string(rune(92)) + `udc00"}`, 422},
		{"a whole pair", "POST", "/api/v1/tasks", `{"title":"` + string(rune(92)) + `ud83d` + string(rune(92)) + `ude80"}`, 201},
		{"a number past numeric", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":1e200000}}`, 422},
		{"a number past numeric behind a second member", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":1e-20000,"k":1}}`, 422},
		{"a number past float64 is kept", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":1e400}}`, 201},
		{"numbers that read back too large", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":[1e9000,1e9000]}}`, 422},
		{"a large number within the limit", "POST", "/api/v1/tasks", `{"title":"t","custom":{"k":1e9000}}`, 201},
		{"tag name NUL", "POST", "/api/v1/tasks/ERG-1/tag", `{"names":["` + nul + `"]}`, 422},
		{"question body NUL", "POST", "/api/v1/tasks/ERG-1/questions", `{"body":"` + nul + `","blocking":false}`, 422},
		{"list filter NUL", "GET", "/api/v1/tasks?project=a%00b", "", 400},
		{"list filter bad bytes", "GET", "/api/v1/tasks?lane=a%FFb", "", 400},
		{"parameter name", "GET", "/api/v1/tasks?a%FFb=1", "", 400},
		{"comment list", "GET", "/api/v1/tasks/ERG-1/comments?kind=a%00b", "", 400},
		{"search", "GET", "/api/v1/tasks/search?q=a%FFb", "", 400},
		{"events", "GET", "/api/v1/events?action=a%00b", "", 400},
		{"path", "GET", "/api/v1/tasks/a%00b", "", 400},
		{"path bad bytes", "GET", "/api/v1/tasks/a%FFb", "", 400},
	} {
		t.Run(c.name, func(t *testing.T) {
			if res := send(c.method, c.path, c.body); res.StatusCode != c.status {
				t.Errorf("want %d, got %d %s", c.status, res.StatusCode, res.Body)
			}
		})
	}
}

// failing is a request body that breaks while it is read.
type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("broken") }

func TestRESTRefusesAnUnstorableKeyAndAnUnreadableBody(t *testing.T) {
	a := newAPI(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(`{"title":"t"}`))
	req.Header.Set("Authorization", "Bearer t")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(transport.IdempotencyKeyHeader, "k"+string([]byte{0xff}))
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	wantProblem(t, replyOf(t, rec), http.StatusBadRequest, "invalid_parameter")
	wantProblem(t, a.do(http.MethodPost, "/api/v1/tasks", "application/json", failing{}), http.StatusBadRequest, "invalid_parameter")
	// with no declared length, only reading it finds that it is over the limit
	long := io.MultiReader(strings.NewReader(`{"title":"`), strings.NewReader(strings.Repeat("x", int(transport.LimitJSON.Body))))
	wantProblem(t, a.do(http.MethodPost, "/api/v1/tasks", "application/json", long), http.StatusRequestEntityTooLarge, "limit_exceeded")
}
