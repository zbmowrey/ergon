package rest_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAttachmentAddIsListedByTaskGetWithInclude(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"one"}`)
	post := a.do(http.MethodPost, "/api/v1/tasks/ERG-1/attachments", "application/json", strings.NewReader(`{"kind":"link","url":"https://example.test/a","title":"A"}`))
	if post.StatusCode != http.StatusCreated || decode(t, post)["kind"] != "link" {
		t.Fatalf("attachment.add: %d %s", post.StatusCode, post.Body)
	}
	bare := decode(t, a.do(http.MethodGet, "/api/v1/tasks/ERG-1", "", nil))
	if _, ok := bare["attachments"]; ok {
		t.Error("task.get without include sent the attachments")
	}
	got := decode(t, a.do(http.MethodGet, "/api/v1/tasks/ERG-1?include=attachments", "", nil))
	items, _ := got["attachments"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["title"] != "A" { //nolint:forcetypeassert // the test reads its own answer
		t.Errorf("attachments: %v", got["attachments"])
	}
}

func TestTaskGetRefusesAListItDoesNotInclude(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"one"}`)
	for _, name := range []string{"comments", "nope"} {
		if res := a.do(http.MethodGet, "/api/v1/tasks/ERG-1?include="+name, "", nil); res.StatusCode != http.StatusBadRequest || decode(t, res)["code"] != "invalid_parameter" {
			t.Errorf("include=%s: %d %s", name, res.StatusCode, res.Body)
		}
	}
}
