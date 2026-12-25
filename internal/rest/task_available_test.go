package rest_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// TestTaskGetCarriesTheBundlesOperationsAndComments: task.get names the operations task.bundle names
// to the same caller, and include=comments adds the first 50, with comment.list's cursor only when
// more follow.
func TestTaskGetCarriesTheBundlesOperationsAndComments(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"one"}`)
	get := func(path string) map[string]any {
		return decode(t, a.do(http.MethodGet, "/api/v1/tasks/ERG-1"+path, "", nil))
	}
	comment := func() {
		a.do(http.MethodPost, "/api/v1/tasks/ERG-1/comments", "application/json", strings.NewReader(`{"body":"a note"}`))
	}
	bare, bundle := get(""), get("/bundle")
	if names, _ := bare["available_operations"].([]any); len(names) == 0 || !reflect.DeepEqual(bare["available_operations"], bundle["available_operations"]) || bare["comments"] != nil {
		t.Errorf("task.get names %v, task.bundle %v; comments not asked for: %v", names, bundle["available_operations"], bare["comments"])
	}
	for range ops.IncludeMax {
		comment()
	}
	full := get("?include=comments")
	if list, _ := full["comments"].([]any); len(list) != ops.IncludeMax || full["comments_next_cursor"] != nil {
		t.Errorf("%d comments, cursor %v", len(list), full["comments_next_cursor"])
	}
	comment()
	more := get("?include=comments")
	cursor, _ := more["comments_next_cursor"].(string)
	if !reflect.DeepEqual(more["comments"], full["comments"]) || cursor == "" {
		t.Fatalf("one more changed the first 50, or left out the cursor %q", cursor)
	}
	if items, _ := get("/comments?cursor=" + cursor)["items"].([]any); len(items) != 1 {
		t.Errorf("after the cursor: %v", items)
	}
}
