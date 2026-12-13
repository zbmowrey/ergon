package acceptance_test

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"
)

// S-32: set up lanes, actors and tags (docs/requirements/system.md). The set-up writes are on REST
// only (05#14, MCP-16); the reads run through both surfaces. The suite's token speaks as the owner
// until credentials (W2-14), so the clauses that need a second actor's token (criterion 3's
// "its tokens stop working" and criterion 5) are tested in tests/feature (P2-f).

// slug is a lane key or handle no other test or run uses.
func slug(prefix string) string {
	return prefix + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func put(t *testing.T, path string, body map[string]any) (int, map[string]any) {
	t.Helper()
	return api(t, http.MethodPut, path, body, "")
}

// listed reports whether a list answer's items hold one whose field is value.
func listed(page map[string]any, field, value string) map[string]any {
	items, _ := page["items"].([]any)
	for _, it := range items {
		if m, _ := it.(map[string]any); m[field] == value {
			return m
		}
	}
	return nil
}

func TestS32_AC1_ANewLaneIsSavedAndRoutesTasks(t *testing.T) {
	from, key := slug("s32-from"), slug("s32-ac1")
	if status, body := put(t, "/lanes/"+from, map[string]any{"name": "Accepted"}); status != http.StatusCreated {
		t.Fatalf("lane.save %s: %d %v", from, status, body)
	}
	status, lane := put(t, "/lanes/"+key, map[string]any{"name": "S-32", "guarded": false, "accepts_from": []string{from}})
	if status != http.StatusCreated || lane["key"] != key || fmt.Sprint(lane["accepts_from"]) != "["+from+"]" || lane["guarded"] != false {
		t.Fatalf("lane.save: %d %v", status, lane)
	}
	_, page := api(t, http.MethodGet, "/lanes", nil, "")
	if got := listed(page, "key", key); got == nil || got["name"] != "S-32" {
		t.Errorf("lane.list over REST: %v", page)
	}
	mcpPage, code := tool(t, mcpSession(t), "lane_list", nil)
	if code != "" || listed(mcpPage, "key", key) == nil {
		t.Errorf("lane_list over MCP: %s %v", code, mcpPage)
	}
	status, task := api(t, http.MethodPost, "/tasks", map[string]any{"title": unique("S32 AC1"), "lane": key}, "")
	if status != http.StatusCreated || task["lane"] != key {
		t.Errorf("a task routed to the new lane: %d %v", status, task)
	}
}

func TestS32_AC2_AnArchivedLaneTakesNoNewTaskAndItsTasksStayReadable(t *testing.T) {
	key := slug("s32-ac2")
	if status, body := put(t, "/lanes/"+key, map[string]any{"name": "Retiring"}); status != http.StatusCreated {
		t.Fatalf("lane.save: %d %v", status, body)
	}
	status, task := api(t, http.MethodPost, "/tasks", map[string]any{"title": unique("S32 AC2"), "lane": key}, "")
	if status != http.StatusCreated {
		t.Fatalf("a task into the lane: %d %v", status, task)
	}
	status, lane := api(t, http.MethodPost, "/lanes/"+key+"/archive", map[string]any{"reason": "S-32 criterion 2"}, "")
	if status != http.StatusOK || lane["archived_at"] == nil {
		t.Fatalf("lane.archive: %d %v", status, lane)
	}
	if status, body := api(t, http.MethodPost, "/tasks", map[string]any{"title": unique("S32 AC2 late"), "lane": key}, ""); status != http.StatusUnprocessableEntity || body["code"] != "validation_failed" {
		t.Errorf("a new task into the archived lane over REST: %d %v", status, body)
	}
	cs := mcpSession(t)
	if _, code := tool(t, cs, "task_create", map[string]any{"title": unique("S32 AC2 mcp"), "lane": key}); code != "validation_failed" {
		t.Errorf("a new task into the archived lane over MCP: %q", code)
	}
	if status, got := api(t, http.MethodGet, "/tasks/"+str(task["id"]), nil, ""); status != http.StatusOK || got["lane"] != key {
		t.Errorf("its task over REST: %d %v", status, got)
	}
	if got, code := tool(t, cs, "task_get", map[string]any{"task": str(task["id"])}); code != "" || got["lane"] != key {
		t.Errorf("its task over MCP: %s %v", code, got)
	}
	_, open := api(t, http.MethodGet, "/lanes", nil, "")
	_, all := api(t, http.MethodGet, "/lanes?include_archived=true", nil, "")
	if listed(open, "key", key) != nil || listed(all, "key", key) == nil {
		t.Errorf("lane.list leaves the archived lane out unless asked: %v / %v", open, all)
	}
}

func TestS32_AC3_ADisabledActorKeepsItsHistory(t *testing.T) {
	handle := slug("s32-ac3")
	after := highWater(t)
	status, actor := put(t, "/actors/"+handle, map[string]any{
		"display_name": "Worker", "kind": "agent", "agent_kind": "claude-code", "capabilities": []string{"read", "consume"},
	})
	if status != http.StatusCreated || actor["disabled_at"] != nil {
		t.Fatalf("actor.save: %d %v", status, actor)
	}
	status, gone := api(t, http.MethodPost, "/actors/"+handle+"/disable", map[string]any{"reason": "S-32 criterion 3"}, "")
	if status != http.StatusOK || gone["disabled_at"] == nil || gone["id"] != actor["id"] {
		t.Fatalf("actor.disable: %d %v", status, gone)
	}
	_, page := api(t, http.MethodGet, "/actors", nil, "")
	if got := listed(page, "handle", handle); got == nil || got["disabled_at"] == nil {
		t.Errorf("actor.list keeps the disabled actor: %v", got)
	}
	if got, code := tool(t, mcpSession(t), "actor_list", nil); code != "" || listed(got, "handle", handle) == nil {
		t.Errorf("actor_list keeps the disabled actor: %s", code)
	}
	var actions []string
	for _, e := range eventsAfter(t, after, 100) {
		if e["entity"] == "actor" && e["entity_id"] == actor["id"] {
			actions = append(actions, str(e["action"]))
		}
	}
	if !slices.Equal(actions, []string{"actor.save", "actor.disable"}) {
		t.Errorf("the actor's events: %v", actions)
	}
}

func TestS32_AC4_AGuardedLaneIsNeverAcceptedFrom(t *testing.T) {
	guarded, other := slug("s32-guarded"), slug("s32-ac4")
	if status, body := put(t, "/lanes/"+guarded, map[string]any{"name": "Owner's", "guarded": true}); status != http.StatusCreated {
		t.Fatalf("lane.save guarded: %d %v", status, body)
	}
	status, body := put(t, "/lanes/"+other, map[string]any{"name": "Other", "accepts_from": []string{guarded}})
	if status != http.StatusUnprocessableEntity || body["code"] != "validation_failed" || !mentions(body, "accepts_from") {
		t.Errorf("a guarded lane in accepts_from: %d %v", status, body)
	}
	if status, body := put(t, "/lanes/"+other, map[string]any{"name": "Other"}); status != http.StatusCreated {
		t.Fatalf("lane.save: %d %v", status, body)
	}
	accepting := slug("s32-accepting")
	if status, body := put(t, "/lanes/"+accepting, map[string]any{"name": "Accepting", "accepts_from": []string{other}}); status != http.StatusCreated {
		t.Fatalf("lane.save accepting: %d %v", status, body)
	}
	if status, body := put(t, "/lanes/"+other, map[string]any{"name": "Other", "guarded": true}); status != http.StatusUnprocessableEntity {
		t.Errorf("guarding a lane another accepts from: %d %v", status, body)
	}
}

// mentions reports whether a problem's errors name field.
func mentions(problem map[string]any, field string) bool {
	errs, _ := problem["errors"].([]any)
	for _, e := range errs {
		if m, _ := e.(map[string]any); m["field"] == field {
			return true
		}
	}
	return false
}
