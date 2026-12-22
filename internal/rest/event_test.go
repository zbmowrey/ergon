package rest_test

import (
	"net/http"
	"testing"
)

func TestEventListPagesInSeqOrderWithACursor(t *testing.T) {
	a := newAPI(t)
	for _, title := range []string{"one", "two", "three"} {
		a.create(`{"title":"` + title + `"}`)
	}
	first := decode(t, a.do(http.MethodGet, "/api/v1/events?after_seq=0&limit=2", "", nil))
	items, _ := first["items"].([]any)
	if len(items) != 2 || seqOf(items[0]) != 1 || seqOf(items[1]) != 2 || first["next_cursor"] != "2" || first["high_water_seq"] != float64(3) {
		t.Fatalf("first page: %v", first)
	}
	rest := decode(t, a.do(http.MethodGet, "/api/v1/events?cursor=2", "", nil))
	if items, _ := rest["items"].([]any); len(items) != 1 || seqOf(items[0]) != 3 || rest["next_cursor"] != nil {
		t.Errorf("last page: %v (next_cursor null on the last page)", rest)
	}
	one := decode(t, a.do(http.MethodGet, "/api/v1/events?task=ERG-2&action=task.create&entity=task", "", nil))
	if items, _ := one["items"].([]any); len(items) != 1 || seqOf(items[0]) != 2 {
		t.Errorf("filtered: %v", one)
	}
}

func TestTaskHistoryListsTheTasksEvents(t *testing.T) {
	a := newAPI(t)
	a.create(`{"title":"one"}`)
	a.create(`{"title":"two","reason":"asked"}`)
	h := decode(t, a.do(http.MethodGet, "/api/v1/tasks/ERG-2/history", "", nil))
	items, _ := h["items"].([]any)
	if len(items) != 1 || h["next_cursor"] != nil {
		t.Fatalf("history: %v", h)
	}
	if _, ok := h["high_water_seq"]; ok {
		t.Error("task.history has no high_water_seq")
	}
	e, _ := items[0].(map[string]any)
	if e["action"] != "task.create" || e["to_status"] != "inbox" || e["from_status"] != nil || e["reason"] != "asked" || e["task_version"] != float64(1) || e["surface"] != "api" {
		t.Errorf("event: %v", e)
	}
	if changes, _ := e["changes"].([]any); len(changes) == 0 {
		t.Errorf("changes: %v", e["changes"])
	}
}

func TestEventReadsRefuseBadPages(t *testing.T) {
	a := newAPI(t)
	for _, c := range []struct {
		path   string
		status int
		code   string
	}{
		{"/api/v1/events?after_seq=x", 400, "invalid_parameter"},
		{"/api/v1/events?limit=many", 400, "invalid_parameter"},
		{"/api/v1/events?limit=500", 422, "validation_failed"},
		{"/api/v1/events?after_seq=-1", 422, "validation_failed"},
		{"/api/v1/events?entity=nope", 422, "validation_failed"},
		{"/api/v1/events?action=a%00b", 400, "invalid_parameter"},
		{"/api/v1/tasks?project=a&project=%00", 400, "invalid_parameter"},
		{"/api/v1/events?task=ERG-9", 404, "not_found"},
		{"/api/v1/tasks/ERG-9/history", 404, "not_found"},
		{"/api/v1/tasks/ERG-9/history?cursor=x", 400, "invalid_parameter"},
	} {
		wantProblem(t, a.do(http.MethodGet, c.path, "", nil), c.status, c.code)
	}
}

func TestAttemptReadsRefuseBadQueries(t *testing.T) {
	a := newAPI(t)
	for _, c := range []struct {
		path   string
		status int
		code   string
	}{
		{"/api/v1/attempts?limit=many", 400, "invalid_parameter"},
		{"/api/v1/attempts?limit=500", 422, "validation_failed"},
		{"/api/v1/attempts?state=stuck", 422, "validation_failed"},
		{"/api/v1/attempts?task=ERG-9", 404, "not_found"},
		{"/api/v1/attempts/x", 422, "validation_failed"},
	} {
		wantProblem(t, a.do(http.MethodGet, c.path, "", nil), c.status, c.code)
	}
}

func seqOf(item any) float64 {
	m, _ := item.(map[string]any)
	n, _ := m["seq"].(float64)
	return n
}
