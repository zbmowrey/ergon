package acceptance_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// P-07: set priority and place a task in the list (docs/requirements/producer.md). Each criterion
// runs through REST and through MCP as P-14's Producer agent: the owner's writes are at their rate
// already, and a new agent costs two of them (W2-15h, W2-28g).

// fileInOrder files tasks with the titles, all with one fresh tag, and returns the tag and keys.
func fileInOrder(t *testing.T, as string, titles ...string) (string, []string) {
	t.Helper()
	tag := slug("p07")
	keys := make([]string, 0, len(titles))
	for _, title := range titles {
		code, body := apiAs(t, as, http.MethodPost, "/tasks", map[string]any{"title": title, "tags": []string{tag}})
		if code != http.StatusCreated {
			t.Fatalf("task.create: %d %v", code, body)
		}
		keys = append(keys, str(body["key"]))
	}
	return tag, keys
}

// orderOf is the keys of the tasks with the tag in the one order (13.5), and each task by key.
func orderOf(t *testing.T, as, tag string) ([]string, map[string]map[string]any) {
	t.Helper()
	code, page := apiAs(t, as, http.MethodGet, "/tasks?view=full&limit=50&tag="+url.QueryEscape(tag), nil)
	if code != http.StatusOK {
		t.Fatalf("task.list: %d %v", code, page)
	}
	items, _ := page["items"].([]any)
	keys, byKey := []string{}, map[string]map[string]any{}
	for _, it := range items {
		task, _ := it.(map[string]any)
		keys = append(keys, str(task["key"]))
		byKey[str(task["key"])] = task
	}
	return keys, byKey
}

// versionOf is the task's version now.
func versionOf(t *testing.T, as, key string) any {
	t.Helper()
	code, task := apiAs(t, as, http.MethodGet, "/tasks/"+key, nil)
	if code != http.StatusOK {
		t.Fatalf("task.get %s: %d %v", key, code, task)
	}
	return task["version"]
}

// caller is who sends a write, and over which surface: "rest" or "mcp".
type caller struct{ as, surface string }

// writeOver sends a task write at the task's version now over one surface: REST's method and
// path, or the tool. It answers "" and the task's priority, or the refusal's code.
func writeOver(t *testing.T, c caller, op, key string, args map[string]any) (string, any) {
	t.Helper()
	as, surface := c.as, c.surface
	args["expected_version"] = versionOf(t, as, key)
	if surface == "rest" {
		method, path := http.MethodPost, "/tasks/"+key+"/move"
		if op == "update" {
			method, path = http.MethodPatch, "/tasks/"+key
		}
		code, body := apiAs(t, as, method, path, args)
		if code == http.StatusOK {
			return "", body["priority"]
		}
		return str(body["code"]), nil
	}
	args["task"] = key
	out, code := tool(t, mcpSessionAs(t, as), "task_"+op, args)
	if code != "" {
		return code, nil
	}
	if op == "move" {
		return "", out["priority"]
	}
	return "", nil
}

func TestP07_AC1_APriorityIsShownAndOrdersTheList(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		tag, k := fileInOrder(t, as, "P07 AC1 low", "P07 AC1 urgent", "P07 AC1 normal", "P07 AC1 high")
		for i, p := range []string{"low", "urgent", "normal", "high"} {
			if code, _ := writeOver(t, caller{as, s}, "update", k[i], map[string]any{"priority": p}); code != "" {
				t.Fatalf("%s: task.update priority %s: %s", s, p, code)
			}
		}
		if code, _ := writeOver(t, caller{as, s}, "update", k[0], map[string]any{"priority": "someday"}); code != "validation_failed" {
			t.Errorf("%s: a priority outside the set: %q", s, code)
		}
		got, tasks := orderOf(t, as, tag)
		if want := []string{k[1], k[3], k[2], k[0]}; !slices.Equal(got, want) || tasks[k[1]]["priority"] != "urgent" {
			t.Errorf("%s: order %v; want urgent, high, normal, low: %v", s, got, want)
		}
	}
}

func TestP07_AC2_APlacedTaskSitsExactlyThereAndNoOtherMoves(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		tag, k := fileInOrder(t, as, "P07 AC2 A", "P07 AC2 B", "P07 AC2 C", "P07 AC2 D")
		for _, step := range []struct {
			key   string
			where map[string]any
			want  []string
		}{
			{k[3], map[string]any{"before": k[1]}, []string{k[0], k[3], k[1], k[2]}},
			{k[0], map[string]any{"after": k[2]}, []string{k[3], k[1], k[2], k[0]}},
			{k[2], map[string]any{"top": "normal"}, []string{k[2], k[3], k[1], k[0]}},
			{k[2], map[string]any{"bottom": "normal"}, []string{k[3], k[1], k[0], k[2]}},
		} {
			if code, _ := writeOver(t, caller{as, s}, "move", step.key, step.where); code != "" {
				t.Fatalf("%s: task.move %s %v: %s", s, step.key, step.where, code)
			}
			if got, _ := orderOf(t, as, tag); !slices.Equal(got, step.want) {
				t.Errorf("%s: after %s %v the order is %v; want %v", s, step.key, step.where, got, step.want)
			}
		}
		// Next to a task of another priority, the moved task takes that priority (OR-2).
		if code, _ := writeOver(t, caller{as, s}, "update", k[1], map[string]any{"priority": "high"}); code != "" {
			t.Fatalf("%s: task.update: %s", s, code)
		}
		code, priority := writeOver(t, caller{as, s}, "move", k[0], map[string]any{"after": k[1]})
		if got, _ := orderOf(t, as, tag); code != "" || priority != "high" || !slices.Equal(got, []string{k[1], k[0], k[3], k[2]}) {
			t.Errorf("%s: after a high task: %q %v, order %v", s, code, priority, got)
		}
	}
}

// Criterion 3: one move over REST and one over MCP, sent at once, into the gap after the first
// task; TS-4 runs the same race on the store (W2-28a).
func TestP07_AC3_TwoMoversIntoOneGapBothLandInOneOrder(t *testing.T) {
	as := producerFor(t)
	cs := mcpSessionAs(t, as)
	for pass := range 5 {
		tag, k := fileInOrder(t, as, "P07 AC3 A", "P07 AC3 B", "P07 AC3 P", "P07 AC3 Q")
		p := map[string]any{"after": k[0], "expected_version": versionOf(t, as, k[2])}
		q := map[string]any{"task": k[3], "after": k[0], "expected_version": versionOf(t, as, k[3]), "idempotency_key": freshKey()}
		var restCode int
		var mcpRes *sdk.CallToolResult
		var mcpErr error
		var wg sync.WaitGroup
		wg.Go(func() { restCode, _, _ = send(as, http.MethodPost, "/tasks/"+k[2]+"/move", p, "") })
		wg.Go(func() {
			mcpRes, mcpErr = cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "task_move", Arguments: q})
		})
		wg.Wait()
		got, tasks := orderOf(t, as, tag)
		again, _ := orderOf(t, as, tag)
		if restCode != http.StatusOK || mcpErr != nil || mcpRes.IsError || !slices.Equal(got, again) || got[0] != k[0] || got[3] != k[1] {
			t.Fatalf("pass %d: REST %d, MCP %v %v; order %v and %v; want both between %s and %s", pass, restCode, mcpErr, mcpRes, got, again, k[0], k[1])
		}
		ordinals := map[any]bool{}
		for _, task := range tasks {
			ordinals[task["ordinal"]] = true
		}
		if len(ordinals) != len(tasks) {
			t.Errorf("pass %d: two tasks share a place: %v", pass, tasks)
		}
	}
}

func TestP07_AC4_AnUnknownOrSelfReferenceIsRefusedAndNothingChanges(t *testing.T) {
	as := producerFor(t)
	for _, s := range []string{"rest", "mcp"} {
		tag, k := fileInOrder(t, as, "P07 AC4 A", "P07 AC4 B")
		before, tasks := orderOf(t, as, tag)
		for _, c := range []struct {
			where map[string]any
			code  string
		}{
			{map[string]any{"before": "ERG-999999999"}, "not_found"},
			{map[string]any{"after": "00000000-0000-7000-8000-000000000000"}, "not_found"},
			{map[string]any{"before": k[1]}, "validation_failed"},
		} {
			if code, _ := writeOver(t, caller{as, s}, "move", k[1], c.where); code != c.code {
				t.Errorf("%s: task.move %v: %q; want %q", s, c.where, code, c.code)
			}
		}
		after, now := orderOf(t, as, tag)
		if !slices.Equal(before, after) || now[k[1]]["version"] != tasks[k[1]]["version"] || now[k[1]]["ordinal"] != tasks[k[1]]["ordinal"] {
			t.Errorf("%s: a refused move changed the list: %v then %v", s, tasks, now)
		}
	}
}
