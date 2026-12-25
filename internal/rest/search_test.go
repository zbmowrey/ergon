package rest_test

import (
	"net/http"
	"strings"
	"testing"
)

// GET /tasks?flag= keeps the tasks with the flag (04#7.2).
func TestTaskListByFlag(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"late","due_at":"2020-01-01T00:00:00Z"}`)
	a.create(`{"title":"in time"}`)
	res := a.do(http.MethodGet, "/api/v1/tasks?flag=overdue", "", nil)
	if items, _ := decode(t, res)["items"].([]any); len(items) != 1 || !strings.Contains(string(res.Body), `"late"`) {
		t.Errorf("flag=overdue: %d %s; want the late task only", res.StatusCode, res.Body)
	}
}

// GET /tasks/search (W3-06): a hit as one row, a miss as an empty list, a named limit past the
// 4,000-character budget, and refusals naming the argument.
func TestTaskSearchRoute(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"Cobalt pipeline stalls","project":"ergon"}`)
	for range 12 {
		a.create(`{"title":"Cobalt ` + strings.Repeat("long words ", 17) + `"}`)
	}
	get := func(query string) *reply { return a.do(http.MethodGet, "/api/v1/tasks/search?"+query, "", nil) }
	res := get("q=cobalt+pipeline&project=ergon")
	items, _ := decode(t, res)["items"].([]any)
	if first, _ := items[0].(map[string]any); res.StatusCode != http.StatusOK || len(items) != 1 || first["matched_field"] != "title" {
		t.Errorf("hit: %d %s", res.StatusCode, res.Body)
	}
	if res = get("q=cobalt"); len(res.Body) >= 4000 || decode(t, res)["truncated"] != true {
		t.Errorf("no limit: %d characters, %s", len(res.Body), res.Body)
	}
	if items, _ = decode(t, get("q=cobalt&limit=13"))["items"].([]any); len(items) != 13 {
		t.Errorf("limit 13: %d items", len(items))
	}
	if res = get("q=zirconium"); res.StatusCode != http.StatusOK || !strings.Contains(string(res.Body), `"items":[]`) {
		t.Errorf("miss: %d %s", res.StatusCode, res.Body)
	}
	for query, field := range map[string]string{"": "q", "q=x": "q", "q=cobalt&limit=26": "limit", "q=cobalt&deleted=include": "deleted", "q=cobalt&attention=stuck": "attention", "q=cobalt&flag=aging": "flag", "q=cobalt&status=nope": "status", "q=cobalt&created_after=monday": "created_after"} {
		if res := get(query); res.StatusCode < 400 || !strings.Contains(string(res.Body), `"`+field+`"`) {
			t.Errorf("%q: %d %s, want a refusal naming %s", query, res.StatusCode, res.Body, field)
		}
	}
}
