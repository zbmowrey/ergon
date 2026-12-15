package acceptance_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
)

// P-09: write the work contract on a task (docs/requirements/producer.md). Criteria 2 and 3 read
// the rendered brief (task.bundle with format brief, W3-04; P2-d). Each criterion runs through REST
// and through MCP, as a Producer agent of its own (the owner's writes are near their rate already).

var (
	contractOnce   sync.Once
	contractSecret string
)

func contractWriter(t *testing.T) string {
	t.Helper()
	contractOnce.Do(func() {
		_, contractSecret = agent(t, slug("p09-producer"), []string{"read", "produce"}, []string{"read", "produce"})
	})
	return contractSecret
}

// contractFields are the nine fields of 02#4.7.
var contractFields = []string{"goal", "scope", "allowed_changes", "verification", "prohibited", "data_handling", "known_context", "deliverable", "escalation"}

// fileForContract files a task as the P-09 agent and returns its id.
func fileForContract(t *testing.T, title string) string {
	t.Helper()
	code, body := apiAs(t, contractWriter(t), http.MethodPost, "/tasks", map[string]any{"title": title, "project": "p09"})
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"])
}

// contractOver sends task.update over one surface as the P-09 agent.
func contractOver(t *testing.T, surface, id string, args map[string]any) (string, map[string]any) {
	t.Helper()
	return updateAsOver(t, contractWriter(t), surface, id, args)
}

// updateAsOver sends task.update over one surface as the holder of secret: the refusal code ("" when
// accepted) and the answer.
func updateAsOver(t *testing.T, secret, surface, id string, args map[string]any) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, secret, http.MethodPatch, "/tasks/"+id, args)
		if status == http.StatusOK {
			return "", body
		}
		return str(body["code"]), body
	}
	in := map[string]any{"task": id}
	maps.Copy(in, args)
	out, code := tool(t, mcpSessionAs(t, secret), "task_update", in)
	return code, out
}

func contractTask(t *testing.T, id string) map[string]any {
	t.Helper()
	code, body := apiAs(t, contractWriter(t), http.MethodGet, "/tasks/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("task.get: %d %v", code, body)
	}
	return body
}

// written is a field's words with their markdown, blank lines, trailing spaces and non-ASCII.
func written(name string) string {
	return "## " + name + "\n\n- first  \n- second `code` é ü 漢字\n\n\n    indented\n"
}

func TestP09_AC1_SomeOrAllContractFieldsAreStoredAsWrittenAndTheOthersStayEmpty(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		for _, names := range [][]string{contractFields[:3], contractFields} {
			id := fileForContract(t, unique("P09 AC1"))
			set := map[string]any{"expected_version": 1}
			for _, n := range names {
				set[n] = written(n)
			}
			if code, out := contractOver(t, s, id, set); code != "" {
				t.Fatalf("%s: %d fields refused: %s %v", s, len(names), code, out)
			}
			checkContract(t, s, contractTask(t, id), names)
		}
	}
}

// checkContract: the fields in names hold their words as written; every other one is null.
func checkContract(t *testing.T, surface string, task map[string]any, names []string) {
	t.Helper()
	for _, f := range contractFields {
		switch {
		case !slices.Contains(names, f) && task[f] != nil:
			t.Errorf("%s: %s is %v with %d fields written; want null", surface, f, task[f], len(names))
		case slices.Contains(names, f) && task[f] != written(f):
			t.Errorf("%s: %s is %q; want it as written %q", surface, f, task[f], written(f))
		}
	}
}

const contractLimit = 64 << 10 // 02#18: each markdown field

func TestP09_AC4_AContractFieldOverTheLimitIsRefusedWithTheLimitAndNothingIsWritten(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		for _, f := range contractFields {
			refusedOverLimit(t, s, f)
		}
		// A field at the limit is accepted.
		id := fileForContract(t, unique("P09 AC4 edge"))
		if code, out := contractOver(t, s, id, map[string]any{"known_context": strings.Repeat("x", contractLimit), "expected_version": 1}); code != "" {
			t.Errorf("%s: a field of exactly %d bytes was refused: %s %v", s, contractLimit, code, out)
		}
	}
}

// refusedOverLimit sends field f one byte over the limit: refused naming the field and the limit,
// the task and the history untouched.
func refusedOverLimit(t *testing.T, surface, f string) {
	t.Helper()
	id := fileForContract(t, unique("P09 AC4 "+f))
	before := highWater(t)
	code, out := contractOver(t, surface, id, map[string]any{f: strings.Repeat("x", contractLimit+1), "expected_version": 1})
	if code != "validation_failed" {
		t.Fatalf("%s %s: refusal %q %v; want validation_failed", surface, f, code, out)
	}
	if j := toJSON(t, out); !strings.Contains(j, `"code":"too_long","field":"`+f+`"`) || !strings.Contains(j, "65536") {
		t.Errorf("%s %s: the refusal does not name the field and the limit: %s", surface, f, j)
	}
	if task := contractTask(t, id); task[f] != nil || num(task["version"]) != 1 {
		t.Errorf("%s %s: the task changed: %v", surface, f, task)
	}
	if after := highWater(t); after != before {
		t.Errorf("%s %s: %d events written; want none", surface, f, after-before)
	}
}

func TestP09_AC2_AFullContractAppearsWordForWordInTheBrief(t *testing.T) {
	key, want := fullContract(t, contractWriter(t), "P09 AC2")
	for _, s := range []string{"rest", "mcp"} {
		got := sections(briefOver(t, contractWriter(t), s, key))
		for _, lb := range briefLabels {
			if got[lb[0]] != want[lb[0]] {
				t.Errorf("%s: %s in the brief is %q, want %q", s, lb[0], got[lb[0]], want[lb[0]])
			}
		}
	}
}

func TestP09_AC3_MissingContractFieldsAreMarkedNoneNotDropped(t *testing.T) {
	id := fileForContract(t, unique("P09 AC3"))
	if code, out := contractOver(t, "rest", id, map[string]any{"scope": written("scope"), "expected_version": 1}); code != "" {
		t.Fatalf("task.update: %s %v", code, out)
	}
	key := str(contractTask(t, id)["key"])
	for _, s := range []string{"rest", "mcp"} {
		brief := briefOver(t, contractWriter(t), s, key)
		got := sections(brief)
		for _, lb := range briefLabels {
			want := map[bool]string{true: written("scope"), false: "none"}[lb[0] == "scope"]
			if v, shown := got[lb[0]]; !shown || v != want {
				t.Errorf("%s: %q is %q (shown %v), want %q", s, lb[1], v, shown, want)
			}
		}
	}
}
