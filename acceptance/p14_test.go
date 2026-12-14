package acceptance_test

import (
	"net/http"
	"slices"
	"sync"
	"testing"
)

// P-14: relate tasks to each other (docs/requirements/producer.md). Each criterion runs through
// REST and through MCP, as a Producer agent of its own: its writes count against its own rate, not
// the owner's that the rest of the suite spends (W2-15h).

// producer is the P-14 tests' agent with read and produce, made once: the owner's writes are near
// their rate already.
var (
	producerOnce   sync.Once
	producerSecret string
)

func producerFor(t *testing.T) string {
	t.Helper()
	producerOnce.Do(func() {
		// relay too: P-17 relays the owner's approval as this agent, which spends none of the owner's writes (W2-35c).
		_, producerSecret = agent(t, slug("p14-producer"), []string{"read", "produce", "relay"}, []string{"read", "produce", "relay"})
	})
	return producerSecret
}

// linkOver sends link.add over one surface: "" and the link (REST) or the tool's result (MCP), or
// the refusal's code and body.
func linkOver(t *testing.T, as, surface string, args map[string]any) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, as, http.MethodPost, "/links", args)
		if status == http.StatusCreated {
			return "", body
		}
		return str(body["code"]), body
	}
	out, code := tool(t, mcpSessionAs(t, as), "link_add", args)
	if link, ok := out["link"].(map[string]any); ok && code == "" {
		return "", link
	}
	return code, out
}

// linksOf reads a task's links with task.get's include.
func linksOf(t *testing.T, as, id string) []map[string]any {
	t.Helper()
	code, body := apiAs(t, as, http.MethodGet, "/tasks/"+id+"?include=links", nil)
	if code != http.StatusOK {
		t.Fatalf("task.get include=links: %d %v", code, body)
	}
	list, _ := body["links"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, l := range list {
		m, _ := l.(map[string]any)
		out = append(out, m)
	}
	return out
}

func fileLinked(t *testing.T, as, title string) (string, string) {
	t.Helper()
	code, body := apiAs(t, as, http.MethodPost, "/tasks", map[string]any{"title": title})
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"]), str(body["key"])
}

func TestP14_AC1_ARelationShowsOnBothTasksAsItsInverse(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		for _, kind := range []string{"depends_on", "supersedes"} {
			a, aKey := fileLinked(t, as, unique("P14 AC1 A"))
			b, bKey := fileLinked(t, as, unique("P14 AC1 B"))
			if code, out := linkOver(t, as, s, map[string]any{"from": aKey, "to": bKey, "kind": kind, "note": "why"}); code != "" {
				t.Fatalf("%s %s: refused %s %v", s, kind, code, out)
			}
			onA, onB := linksOf(t, as, a), linksOf(t, as, b)
			if len(onA) != 1 || len(onB) != 1 || onA[0]["id"] != onB[0]["id"] {
				t.Fatalf("%s %s: A lists %v, B lists %v; want the one link on both", s, kind, onA, onB)
			}
			// A reads "depends on B"; B, the to end, reads the inverse "blocks A" (02#7).
			if l := onB[0]; l["kind"] != kind || l["from_task"] != aKey || l["to_task"] != bKey || l["note"] != "why" {
				t.Errorf("%s %s: B shows %v", s, kind, l)
			}
		}
	}
}

func TestP14_AC2_ADependencyThatWouldCloseACycleIsRefusedAndTheErrorNamesTheCycle(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		_, k1 := fileLinked(t, as, unique("P14 AC2 one"))
		_, k2 := fileLinked(t, as, unique("P14 AC2 two"))
		_, k3 := fileLinked(t, as, unique("P14 AC2 three"))
		for _, pair := range [][2]string{{k1, k2}, {k2, k3}} {
			if code, out := linkOver(t, as, s, map[string]any{"from": pair[0], "to": pair[1], "kind": "depends_on"}); code != "" {
				t.Fatalf("%s: %s on %s refused: %s %v", s, pair[0], pair[1], code, out)
			}
		}
		before := highWater(t)
		code, out := linkOver(t, as, s, map[string]any{"from": k3, "to": k1, "kind": "depends_on"})
		cycle := out["cycle"]
		if s == "mcp" {
			details, _ := out["details"].(map[string]any)
			cycle = details["cycle"]
		}
		keys, _ := cycle.([]any)
		if code != "cycle" || !slices.Equal(keys, []any{k3, k1, k2, k3}) {
			t.Errorf("%s: %s %v; want cycle naming %s, %s, %s, %s", s, code, out, k3, k1, k2, k3)
		}
		if after := highWater(t); after != before {
			t.Errorf("%s: the refused link wrote %d events", s, after-before)
		}
	}
}

func TestP14_AC3_ARelationToAMissingTaskOrToItselfIsRefused(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		_, key := fileLinked(t, as, unique("P14 AC3"))
		if code, out := linkOver(t, as, s, map[string]any{"from": key, "to": "ERG-999999", "kind": "related_to"}); code != "not_found" {
			t.Errorf("%s: a missing task: %s %v", s, code, out)
		}
		if code, out := linkOver(t, as, s, map[string]any{"from": key, "to": key, "kind": "related_to"}); code != "validation_failed" {
			t.Errorf("%s: the task itself: %s %v", s, code, out)
		}
	}
}

func TestP14_AC4_ARemovedRelationLeavesBothTasksAndTheHistoryRecordsIt(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		a, aKey := fileLinked(t, as, unique("P14 AC4 A"))
		b, bKey := fileLinked(t, as, unique("P14 AC4 B"))
		code, link := linkOver(t, as, s, map[string]any{"from": aKey, "to": bKey, "kind": "depends_on"})
		if code != "" {
			t.Fatalf("%s: link.add refused: %s %v", s, code, link)
		}
		before := highWater(t)
		if s == "rest" {
			code, body := apiAs(t, as, http.MethodDelete, "/links/"+str(link["id"])+"?reason=filed+in+error", nil)
			if code != http.StatusOK {
				t.Fatalf("rest: link.remove: %d %v", code, body)
			}
		} else if _, code := tool(t, mcpSessionAs(t, as), "link_remove", map[string]any{"link": link["id"], "reason": "filed in error"}); code != "" {
			t.Fatalf("mcp: link_remove refused: %s", code)
		}
		if onA, onB := linksOf(t, as, a), linksOf(t, as, b); len(onA) != 0 || len(onB) != 0 {
			t.Errorf("%s: after the removal A lists %v and B %v", s, onA, onB)
		}
		events := eventsOf(t, before, a)
		if len(events) != 1 || events[0]["action"] != "link.remove" || events[0]["reason"] != "filed in error" ||
			!hasChange(events[0], "kind", "depends_on", nil) {
			t.Errorf("%s: the history of the removal: %v", s, events)
		}
	}
}
