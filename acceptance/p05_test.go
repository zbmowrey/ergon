package acceptance_test

import (
	"net/http"
	"sync"
	"testing"
)

// P-05: file several related tasks in one call (docs/requirements/producer.md). Each criterion runs
// through REST and through MCP, as an agent of its own (batcherFor): the owner's and P-14's agent's
// write rates are spent by the rest of the suite.

var (
	batcherOnce   sync.Once
	batcherSecret string
)

func batcherFor(t *testing.T) string {
	t.Helper()
	batcherOnce.Do(func() {
		_, batcherSecret = agent(t, slug("p05-producer"), []string{"read", "produce"}, []string{"read", "produce"})
	})
	return batcherSecret
}

// batchOver sends task.create_batch over one surface with key ("" for a fresh one): "" and the
// filed items as {local_name, id, key}, or the refusal's code and body.
func batchOver(t *testing.T, as, surface, key string, items []map[string]any) (string, []map[string]any, map[string]any) {
	t.Helper()
	if surface == "rest" {
		return batchOverREST(t, as, key, items)
	}
	args := map[string]any{"items": items}
	if key != "" {
		args["idempotency_key"] = key
	}
	out, code := tool(t, mcpSessionAs(t, as), "task_create_batch", args)
	if code != "" {
		return code, nil, out
	}
	created, _ := out["created"].([]any)
	got := make([]map[string]any, 0, len(created))
	for _, c := range created {
		m, _ := c.(map[string]any)
		ref, _ := m["task"].(map[string]any)
		got = append(got, map[string]any{"local_name": m["local_name"], "id": ref["id"], "key": ref["key"]})
	}
	return "", got, nil
}

func batchOverREST(t *testing.T, as, key string, items []map[string]any) (string, []map[string]any, map[string]any) {
	t.Helper()
	status, body, err := send(as, http.MethodPost, "/tasks/create_batch", map[string]any{"items": items}, key)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusCreated {
		return str(body["code"]), nil, body
	}
	list, _ := body["items"].([]any)
	got := make([]map[string]any, 0, len(list))
	for _, item := range list {
		m, _ := item.(map[string]any)
		got = append(got, m)
	}
	return "", got, nil
}

// aPlan is three items: a plan, and two steps under it, the second depending on the first.
func aPlan(title string) []map[string]any {
	return []map[string]any{
		{"local_name": "plan", "title": title + " plan"},
		{"local_name": "build", "title": title + " build", "parent": "@plan"},
		{"local_name": "ship", "title": title + " ship", "parent": "@plan", "links": []any{map[string]any{"kind": "depends_on", "to": "@build"}}},
	}
}

func TestP05_AC1_ABatchFilesEveryTaskWithItsRelationsAndMapsEachLocalName(t *testing.T) {
	as := batcherFor(t)
	for _, s := range []string{"rest", "mcp"} {
		code, got, out := batchOver(t, as, s, "", aPlan(unique("P05 AC1")))
		if code != "" || len(got) != 3 {
			t.Fatalf("%s: %q %v %v", s, code, got, out)
		}
		ids := idsByName(t, s, got)
		for _, child := range []string{"build", "ship"} {
			if _, task := apiAs(t, as, http.MethodGet, "/tasks/"+str(got[indexOf(child)]["key"]), nil); task["parent_id"] != ids["plan"] {
				t.Errorf("%s: %s has parent %v; want the plan %v", s, child, task["parent_id"], ids["plan"])
			}
		}
		_, ship := apiAs(t, as, http.MethodGet, "/tasks/"+str(got[2]["key"])+"?include=links", nil)
		links, _ := ship["links"].([]any)
		if len(links) != 1 || !linksTo(links[0], "depends_on", ids["build"]) {
			t.Errorf("%s: ship's links are %v; want one depends_on to build %v", s, links, ids["build"])
		}
	}
}

// idsByName checks the answer maps each local name, in input order, to its id and key.
func idsByName(t *testing.T, s string, got []map[string]any) map[string]any {
	t.Helper()
	ids := map[string]any{}
	for i, name := range []string{"plan", "build", "ship"} {
		if got[i]["local_name"] != name || str(got[i]["id"]) == "" || str(got[i]["key"]) == "" {
			t.Fatalf("%s: item %d answered %v; want %s with its id and key", s, i, got[i], name)
		}
		ids[name] = got[i]["id"]
	}
	return ids
}

func indexOf(name string) int { return map[string]int{"plan": 0, "build": 1, "ship": 2}[name] }

// linksTo reports whether a link of task.get's include=links is of kind and ends at the task id.
func linksTo(link any, kind string, id any) bool {
	l, _ := link.(map[string]any)
	return l["kind"] == kind && l["to_task_id"] == id
}

func TestP05_AC2_OneInvalidTaskFilesNoneAndNamesTheItemAndTheField(t *testing.T) {
	as := batcherFor(t)
	for _, s := range []string{"rest", "mcp"} {
		items := aPlan(unique("P05 AC2"))
		items[2]["priority"] = "someday"
		before := highWater(t)
		code, _, out := batchOver(t, as, s, "", items)
		if code != "validation_failed" || !namesField(out, "items/2/priority") {
			t.Errorf("%s: %q %v; want validation_failed naming items/2/priority", s, code, out)
		}
		if after := highWater(t); after != before {
			t.Errorf("%s: a refused batch wrote %d events", s, after-before)
		}
	}
}

func TestP05_AC3_ABatchSentAgainWithItsKeyDuplicatesNothing(t *testing.T) {
	as := batcherFor(t)
	for _, s := range []string{"rest", "mcp"} {
		key, items := freshKey(), aPlan(unique("P05 AC3"))
		_, first, _ := batchOver(t, as, s, key, items)
		before := highWater(t)
		code, again, out := batchOver(t, as, s, key, items)
		if code != "" || len(again) != len(first) {
			t.Fatalf("%s: the retry: %q %v", s, code, out)
		}
		for i := range first {
			if again[i]["id"] != first[i]["id"] {
				t.Errorf("%s: the retry answered %v for item %d; the first call %v", s, again[i], i, first[i])
			}
		}
		if after := highWater(t); after != before {
			t.Errorf("%s: the retry wrote %d events", s, after-before)
		}
	}
}
