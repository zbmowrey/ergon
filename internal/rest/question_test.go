package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/rest"
)

// The question routes refuse a body or a query they do not take, page by next_cursor, and task.get
// shows a task's questions when asked to (W4-06).
func TestTheQuestionRoutesRefuseWhatTheyDoNotTake(t *testing.T) {
	a := asOwner(t)
	post := func(path, body string) *reply {
		return a.do(http.MethodPost, rest.Prefix+path, "application/json", strings.NewReader(body))
	}
	get := func(path string) *reply { return a.do(http.MethodGet, rest.Prefix+path, "", nil) }
	if res := post("/tasks", `{"title":"asks"}`); res.StatusCode != http.StatusCreated {
		t.Fatalf("task: %d %s", res.StatusCode, res.Body)
	}
	for _, body := range []string{`{"body":"First?","recommendation":null}`, `{"body":"Second?","blocking":false}`} {
		if res := post("/tasks/ERG-1/questions", body); res.StatusCode != http.StatusCreated {
			t.Fatalf("question.ask %s: %d %s", body, res.StatusCode, res.Body)
		}
	}
	for _, body := range []string{`{"body":5}`, `{"body":"Third?","bogus":true}`} {
		if res := post("/tasks/ERG-1/questions", body); res.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("question.ask %s: %d %s", body, res.StatusCode, res.Body)
		}
	}
	for _, q := range []string{"blocking=maybe", "limit=x", "bogus=1"} {
		if res := get("/questions?" + q); res.StatusCode != http.StatusBadRequest {
			t.Errorf("question.list ?%s: %d %s", q, res.StatusCode, res.Body)
		}
	}
	if res := get("/questions?limit=1"); res.StatusCode != http.StatusOK || !strings.Contains(string(res.Body), `"next_cursor":"1"`) {
		t.Errorf("a page of one: %d %s", res.StatusCode, res.Body)
	}
	if res := get("/tasks/ERG-1?include=questions"); res.StatusCode != http.StatusOK || !strings.Contains(string(res.Body), `"key":"Q-2"`) {
		t.Errorf("task.get with questions: %d %s", res.StatusCode, res.Body)
	}
}
