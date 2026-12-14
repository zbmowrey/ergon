package acceptance_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// P-22: store a field Ergon has no name for (docs/requirements/producer.md). Criterion 1's "shown
// on the detail pane" is O-03's (phase 5; P2-e): here custom reads back through task.get. Each
// criterion runs through REST and MCP as P-14's Producer agent (producerFor).

// manyKeys is a custom object of n keys.
func manyKeys(n int) map[string]any {
	m := make(map[string]any, n)
	for i := range n {
		m[fmt.Sprintf("k%02d", i)] = i
	}
	return m
}

func TestP22_AC1_CustomKeysAndValuesAreStoredAndReturnedOnRead(t *testing.T) {
	first := map[string]any{"ticket": "OPS-12", "score": 4.5, "nested": map[string]any{"list": []any{1.0, "two", nil, true}}}
	second := map[string]any{"ticket": "OPS-13"}
	for _, s := range []string{"rest", "mcp"} {
		code, task := createOver(t, s, map[string]any{"title": unique("P22 AC1"), "custom": first})
		if code != "" {
			t.Fatalf("%s: task.create refused: %s %v", s, code, task)
		}
		id := str(task["id"])
		if got := timesTask(t, id)["custom"]; !reflect.DeepEqual(got, first) {
			t.Errorf("%s create: custom read back as %v, want %v", s, got, first)
		}
		// On update the object is replaced whole (API-02).
		if code, out := updateAsOver(t, producerFor(t), s, id, map[string]any{"expected_version": 1, "custom": second}); code != "" {
			t.Fatalf("%s: task.update refused: %s %v", s, code, out)
		}
		if got := timesTask(t, id)["custom"]; !reflect.DeepEqual(got, second) {
			t.Errorf("%s update: custom read back as %v, want %v", s, got, second)
		}
	}
}

func TestP22_AC2_OverFiftyKeysOrSixteenKBIsRefusedWithTheLimit(t *testing.T) {
	big := map[string]any{"blob": strings.Repeat("x", 16<<10)}
	for _, s := range []string{"rest", "mcp"} {
		if code, out := createOver(t, s, map[string]any{"title": unique("P22 AC2 fifty"), "custom": manyKeys(50)}); code != "" {
			t.Errorf("%s: 50 keys refused: %s %v", s, code, out)
		}
		before := highWater(t)
		code, out := createOver(t, s, map[string]any{"title": unique("P22 AC2 keys"), "custom": manyKeys(51)})
		refusedNaming(t, s+" 51 keys", code, out, "too_long")
		if j := toJSON(t, out); !strings.Contains(j, `"max":50`) {
			t.Errorf("%s 51 keys: the refusal does not give the limit: %s", s, j)
		}
		code, out = createOver(t, s, map[string]any{"title": unique("P22 AC2 bytes"), "custom": big})
		refusedNaming(t, s+" 16 KB", code, out, "too_long")
		if j := toJSON(t, out); !strings.Contains(j, `"max":16384`) {
			t.Errorf("%s 16 KB: the refusal does not give the limit: %s", s, j)
		}
		if after := highWater(t); after != before {
			t.Errorf("%s: %d events written by refused writes; want none", s, after-before)
		}
		// On update too, and the task keeps what it held.
		code, task := createOver(t, s, map[string]any{"title": unique("P22 AC2 update"), "custom": map[string]any{"a": 1}})
		if code != "" {
			t.Fatalf("%s: task.create refused: %s %v", s, code, task)
		}
		id := str(task["id"])
		code, out = updateAsOver(t, producerFor(t), s, id, map[string]any{"expected_version": 1, "custom": manyKeys(51)})
		refusedNaming(t, s+" update", code, out, "too_long")
		if got := timesTask(t, id); num(got["version"]) != 1 || !reflect.DeepEqual(got["custom"], map[string]any{"a": 1.0}) {
			t.Errorf("%s update: the task changed: %v", s, got)
		}
	}
}

func TestP22_AC3_AKeyThatClashesWithANamedFieldIsRefused(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		for _, key := range []string{"title", "Due_At"} {
			code, out := createOver(t, s, map[string]any{"title": unique("P22 AC3"), "custom": map[string]any{"ok": 1, key: "x"}})
			refusedNaming(t, s+" "+key, code, out, "not_allowed")
			if j := toJSON(t, out); !strings.Contains(j, key) {
				t.Errorf("%s: the refusal does not name the key %q: %s", s, key, j)
			}
		}
		code, task := createOver(t, s, map[string]any{"title": unique("P22 AC3 update")})
		if code != "" {
			t.Fatalf("%s: task.create refused: %s %v", s, code, task)
		}
		code, out := updateAsOver(t, producerFor(t), s, str(task["id"]), map[string]any{"expected_version": 1, "custom": map[string]any{"priority": "high"}})
		refusedNaming(t, s+" update", code, out, "not_allowed")
	}
}
