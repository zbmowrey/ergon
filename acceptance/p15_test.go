package acceptance_test

import (
	"maps"
	"net/http"
	"reflect"
	"sync"
	"testing"
)

// P-15: split a task into smaller ones (docs/requirements/producer.md; 02#13.6). Each criterion
// runs through REST and MCP as an agent of its own: P-14's producerFor is at its write rate on CI.

var (
	splitterOnce   sync.Once
	splitterSecret string
)

func splitter(t *testing.T) string {
	t.Helper()
	splitterOnce.Do(func() {
		_, splitterSecret = agent(t, slug("p15-splitter"), []string{"read", "produce"}, []string{"read", "produce"})
	})
	return splitterSecret
}

// splitFile files a task that must be accepted and returns its id.
func splitFile(t *testing.T, surface string, args map[string]any) string {
	t.Helper()
	code, task := createAs(t, splitter(t), surface, args)
	if code != "" {
		t.Fatalf("%s: task.create refused: %s %v", surface, code, task)
	}
	return str(task["id"])
}

// splitGet reads a task over one surface with its children.
func splitGet(t *testing.T, surface, id string) map[string]any {
	t.Helper()
	if surface == "rest" {
		code, body := apiAs(t, splitter(t), http.MethodGet, "/tasks/"+id+"?include=children", nil)
		if code != http.StatusOK {
			t.Fatalf("task.get: %d %v", code, body)
		}
		return body
	}
	out, code := tool(t, mcpSessionAs(t, splitter(t)), "task_get", map[string]any{"task": id, "include": []string{"children"}})
	if code != "" {
		t.Fatalf("task_get: %s %v", code, out)
	}
	return out
}

func withParent(parent string, args map[string]any) map[string]any {
	out := map[string]any{"parent_id": parent}
	maps.Copy(out, args)
	return out
}

// childIDs are the ids of a task's children as task.get lists them, each row checked for its key
// and status.
func childIDs(t *testing.T, surface string, got map[string]any) map[string]bool {
	t.Helper()
	children, _ := got["children"].([]any)
	ids := map[string]bool{}
	for _, c := range children {
		row, _ := c.(map[string]any)
		ids[str(row["id"])] = true
		if row["status"] != "inbox" || str(row["key"]) == "" {
			t.Errorf("%s: a child's row has no status or key: %v", surface, row)
		}
	}
	return ids
}

func TestP15_AC1_TheParentListsItsChildrenWithStatusAndEachNamesItsParent(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		parent := splitFile(t, s, map[string]any{"title": unique("P15 AC1 parent")})
		fresh := splitFile(t, s, withParent(parent, map[string]any{"title": unique("P15 AC1 new child")}))
		existing := splitFile(t, s, map[string]any{"title": unique("P15 AC1 existing")})
		if code, out := updateAsOver(t, splitter(t), s, existing, map[string]any{"expected_version": 1, "parent_id": parent}); code != "" {
			t.Fatalf("%s: linking an existing task: %s %v", s, code, out)
		}
		ids := childIDs(t, s, splitGet(t, s, parent))
		if len(ids) != 2 || !ids[fresh] || !ids[existing] {
			t.Errorf("%s: children %v, want %s and %s", s, ids, fresh, existing)
		}
		for _, c := range []string{fresh, existing} {
			if p := splitGet(t, s, c)["parent_id"]; p != parent {
				t.Errorf("%s: child %s names parent %v, want %s", s, c, p, parent)
			}
		}
	}
}

func TestP15_AC2_TheParentShowsHowManyChildrenAreDoneOutOfHowMany(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		parent := splitFile(t, s, map[string]any{"title": unique("P15 AC2 parent")})
		var kids []string
		for range 3 {
			kids = append(kids, splitFile(t, s, withParent(parent, map[string]any{"title": unique("P15 AC2 child")})))
		}
		if code, out := (mover{splitter(t), s}).move(t, "close", kids[0], map[string]any{"reason": "done outside Ergon"}); code != "" {
			t.Fatalf("%s: task.close: %s %v", s, code, out)
		}
		got := splitGet(t, s, parent)
		want := map[string]any{"total": 3.0, "open": 2.0, "done": 1.0, "dropped": 0.0}
		if !reflect.DeepEqual(got["child_counts"], want) || got["closable"] != false {
			t.Errorf("%s: child_counts %v closable %v, want %v and false", s, got["child_counts"], got["closable"], want)
		}
		// Derived, never typed: child_counts is no field a caller writes.
		code, out := updateAsOver(t, splitter(t), s, parent, map[string]any{"expected_version": 1, "child_counts": map[string]any{"total": 9}})
		if code == "" {
			t.Errorf("%s: child_counts was written: %v", s, out)
		}
		if leaf := splitGet(t, s, kids[1]); leaf["child_counts"] != nil {
			t.Errorf("%s: a task with no children shows counts: %v", s, leaf["child_counts"])
		}
	}
}

func TestP15_AC3_ACopyOfProjectTagsAndContractIsTakenOnceAndThenGoesItsOwnWay(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		parent := splitFile(t, s, map[string]any{
			"title": unique("P15 AC3 parent"), "project": "p15", "tags": []string{"split"}, "goal": "the parent's goal", "scope": "the parent's scope",
		})
		kid := splitFile(t, s, withParent(parent, map[string]any{"title": unique("P15 AC3 child"), "inherit": []string{"classification", "tags", "contract"}}))
		got := splitGet(t, s, kid)
		if got["project"] != "p15" || !reflect.DeepEqual(got["tags"], []any{"split"}) || got["goal"] != "the parent's goal" || got["scope"] != "the parent's scope" {
			t.Fatalf("%s: the child did not copy: %v", s, got)
		}
		if code, out := updateAsOver(t, splitter(t), s, parent, map[string]any{"expected_version": 1, "goal": "a new goal"}); code != "" {
			t.Fatalf("%s: %s %v", s, code, out)
		}
		if code, out := updateAsOver(t, splitter(t), s, kid, map[string]any{"expected_version": 1, "project": "elsewhere"}); code != "" {
			t.Fatalf("%s: %s %v", s, code, out)
		}
		if g := splitGet(t, s, kid)["goal"]; g != "the parent's goal" {
			t.Errorf("%s: the parent's edit reached the child: %v", s, g)
		}
		if p := splitGet(t, s, parent)["project"]; p != "p15" {
			t.Errorf("%s: the child's edit reached the parent: %v", s, p)
		}
		plain := splitFile(t, s, withParent(parent, map[string]any{"title": unique("P15 AC3 no copy")}))
		if g := splitGet(t, s, plain); g["project"] != nil || g["goal"] != nil {
			t.Errorf("%s: a child that asked for no copy got one: %v", s, g)
		}
	}
}

func TestP15_AC4_ALinkThatWouldMakeATaskItsOwnAncestorIsRefused(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		top := splitFile(t, s, map[string]any{"title": unique("P15 AC4 top")})
		mid := splitFile(t, s, withParent(top, map[string]any{"title": unique("P15 AC4 mid")}))
		low := splitFile(t, s, withParent(mid, map[string]any{"title": unique("P15 AC4 low")}))
		before := highWater(t)
		for _, under := range []string{top, low} {
			code, out := updateAsOver(t, splitter(t), s, top, map[string]any{"expected_version": 1, "parent_id": under})
			if code != "cycle" {
				t.Errorf("%s: top under %s: %q %v, want cycle", s, under, code, out)
			}
		}
		if after := highWater(t); after != before {
			t.Errorf("%s: %d events written by refused links; want none", s, after-before)
		}
		if p := splitGet(t, s, top)["parent_id"]; p != nil {
			t.Errorf("%s: top has a parent now: %v", s, p)
		}
	}
}
