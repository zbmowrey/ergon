package acceptance_test

import (
	"maps"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// S-05: every change is one audited event (docs/requirements/system.md). Each criterion runs
// through REST and through MCP.

// filed is what a surface answers of a task it filed, or the refusal's code.
type filed struct {
	id, code          string
	version, eventSeq float64
}

// surface files a task through one surface, with the idempotency key when it is not empty.
type surface struct {
	name string
	file func(t *testing.T, fields map[string]any, key string) filed
}

func surfaces(t *testing.T) []surface {
	t.Helper()
	return surfacesAs(t, token)
}

// surfacesAs are the surfaces as the holder of secret: a test that writes a lot files as an agent
// of its own, since the owner's writes are near their rate (shard ergon-acceptance-shares-owner-rate).
func surfacesAs(t *testing.T, secret string) []surface {
	t.Helper()
	cs := mcpSessionAs(t, secret)
	if cs == nil {
		t.Fatal("could not connect to /mcp")
	}
	return []surface{
		{"rest", func(t *testing.T, fields map[string]any, key string) filed {
			t.Helper()
			status, body, err := send(secret, http.MethodPost, "/tasks", fields, key)
			if err != nil {
				t.Fatalf("POST /tasks: %v", err)
			}
			if status != http.StatusCreated {
				return filed{code: str(body["code"])}
			}
			return filed{id: str(body["id"]), version: num(body["version"]), eventSeq: num(body["last_event_seq"])}
		}},
		{"mcp", func(t *testing.T, fields map[string]any, key string) filed {
			t.Helper()
			args := maps.Clone(fields)
			if args == nil {
				args = map[string]any{}
			}
			if key != "" {
				args["idempotency_key"] = key
			}
			return fileOverMCP(t, cs, args)
		}},
	}
}

func fileOverMCP(t *testing.T, cs *sdk.ClientSession, args map[string]any) filed {
	t.Helper()
	out, code := tool(t, cs, "task_create", args)
	if code != "" {
		return filed{code: code}
	}
	ref, _ := out["task"].(map[string]any)
	return filed{id: str(ref["id"]), version: num(ref["version"]), eventSeq: num(ref["last_event_seq"])}
}

// unique makes a title no other test or run files.
func unique(prefix string) string {
	return prefix + " " + strconv.FormatInt(time.Now().UnixNano(), 36)
}

// eventsOf is the events after seq about the task with id.
func eventsOf(t *testing.T, after int64, id string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, e := range eventsAfter(t, after, 200) {
		if e["task_id"] == id {
			out = append(out, e)
		}
	}
	return out
}

func TestS05_AC1_AChangeWritesOneEventWithActorOperationFieldsAndReason(t *testing.T) {
	for _, s := range surfaces(t) {
		t.Run(s.name, func(t *testing.T) { checkOneEventPerChange(t, s) })
	}
}

func checkOneEventPerChange(t *testing.T, s surface) {
	t.Helper()
	before := highWater(t)
	title := unique("S05 AC1")
	got := s.file(t, map[string]any{"title": title, "reason": "the owner asked"}, "")
	if got.code != "" {
		t.Fatalf("task.create refused: %s", got.code)
	}
	events := eventsOf(t, before, got.id)
	if len(events) != 1 {
		t.Fatalf("%d events for one change, want exactly 1", len(events))
	}
	e := events[0]
	if e["action"] != "task.create" || str(e["actor"]) == "" || e["surface"] != map[string]string{"rest": "api", "mcp": "mcp"}[s.name] || e["reason"] != "the owner asked" {
		t.Errorf("the event does not name the operation, actor and reason: %v", e)
	}
	if num(e["seq"]) != got.eventSeq || num(e["task_version"]) != got.version {
		t.Errorf("event seq %v version %v; the answer says %v and %v (one transaction)", e["seq"], e["task_version"], got.eventSeq, got.version)
	}
	if !hasChange(e, "title", nil, title) {
		t.Errorf("changes do not hold the title before (null) and after: %v", e["changes"])
	}
}

func hasChange(e map[string]any, field string, before, after any) bool {
	changes, _ := e["changes"].([]any)
	for _, c := range changes {
		m, _ := c.(map[string]any)
		if m["field"] == field && m["before"] == before && m["after"] == after {
			return true
		}
	}
	return false
}

func TestS05_AC2_AReplayWritesNoEventAndMovesNoVersion(t *testing.T) {
	for _, s := range surfaces(t) {
		t.Run(s.name, func(t *testing.T) {
			before := highWater(t)
			key := unique("s05-ac2-" + s.name)
			fields := map[string]any{"title": unique("S05 AC2")}
			first, again := s.file(t, fields, key), s.file(t, fields, key)
			if first.code != "" || again.id != first.id || again.version != first.version {
				t.Fatalf("the replay did not return the first answer: %+v then %+v", first, again)
			}
			if n := len(eventsOf(t, before, first.id)); n != 1 {
				t.Errorf("%d events after a call and its replay, want 1", n)
			}
			if status, task := api(t, http.MethodGet, "/tasks/"+first.id, nil, ""); status != http.StatusOK || num(task["version"]) != 1 {
				t.Errorf("after the replay: %d, version %v, want 1", status, task["version"])
			}
		})
	}
}

func TestS05_AC3_NoOperationChangesOrDeletesAnEvent(t *testing.T) {
	s := surfaces(t)[0]
	before := highWater(t)
	got := s.file(t, map[string]any{"title": unique("S05 AC3")}, "")
	events := eventsOf(t, before, got.id)
	if len(events) != 1 {
		t.Fatalf("%d events, want 1", len(events))
	}
	seq := strconv.FormatInt(int64(num(events[0]["seq"])), 10)
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, path := range []string{"/events", "/events/" + seq} {
			if status, _ := api(t, method, path, map[string]any{"reason": "x"}, "k-"+method+path); status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: %d, want no such route", method, path, status)
			}
		}
	}
	list, err := mcpSession(t).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tl := range list.Tools {
		if strings.HasPrefix(tl.Name, "event_") && tl.Name != "event_list" {
			t.Errorf("tool %s acts on events (only redaction may, S-06)", tl.Name)
		}
	}
	if again := eventsOf(t, before, got.id); len(again) != 1 || again[0]["id"] != events[0]["id"] || !sameChanges(again[0], events[0]) {
		t.Errorf("the event changed: %v, was %v", again, events)
	}
}

func sameChanges(a, b map[string]any) bool {
	ca, _ := a["changes"].([]any)
	cb, _ := b["changes"].([]any)
	return len(ca) == len(cb)
}

func TestS05_AC4_AFailedCallWritesNoEventAndChangesNothing(t *testing.T) {
	for _, s := range surfaces(t) {
		t.Run(s.name, func(t *testing.T) { checkARefusalLeavesNoTrace(t, s) })
	}
}

func checkARefusalLeavesNoTrace(t *testing.T, s surface) {
	t.Helper()
	ref := unique("s05-ac4")
	kept := s.file(t, map[string]any{"title": unique("S05 AC4 kept"), "external_ref": ref}, "")
	if kept.code != "" {
		t.Fatalf("task.create refused: %s", kept.code)
	}
	before := highWater(t)
	refusedTitle := unique("S05 AC4 refused")
	for _, fields := range []map[string]any{
		{"title": refusedTitle, "external_ref": ref}, // duplicate: refused inside the unit of work
		{"title": refusedTitle, "effort": 99},        // invalid: refused before it
	} {
		if got := s.file(t, fields, ""); got.code == "" {
			t.Fatalf("%v was filed, want a refusal", fields)
		}
	}
	for _, e := range eventsAfter(t, before, 200) {
		if hasChange(e, "title", nil, refusedTitle) || e["task_id"] == kept.id {
			t.Errorf("a refused call wrote an event: %v", e)
		}
	}
	status, task := api(t, http.MethodGet, "/tasks/"+kept.id, nil, "")
	if status != http.StatusOK || num(task["version"]) != 1 || task["external_ref"] != ref {
		t.Errorf("the task the refusal touched changed: %d %v", status, task)
	}
}
