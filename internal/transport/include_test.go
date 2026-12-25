package transport_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestParseIncludeTakesOnlyTheListsThatExist(t *testing.T) {
	if got, problem := transport.ParseInclude([]string{"attachments,attachments", ""}); problem != "" || len(got) != 1 || got[0] != "attachments" {
		t.Errorf("got %v %q", got, problem)
	}
	if got, problem := transport.ParseInclude(nil); problem != "" || got != nil {
		t.Errorf("no include: %v %q", got, problem)
	}
	for name, say := range map[string]string{"attempts": "not included yet", "nope": "not a list"} {
		if _, problem := transport.ParseInclude([]string{"attachments," + name}); !strings.Contains(problem, say) {
			t.Errorf("%s: %q, want %q", name, problem, say)
		}
	}
}

func TestTaskWithJSONHasAParentsCountsAndChildren(t *testing.T) {
	kid := domain.Task{Key: "ERG-2", Title: "kid", Status: domain.StatusDone}
	got := transport.TaskWithJSON(ops.TaskWith{Task: domain.Task{Key: "ERG-1"}, Children: &ops.ChildCounts{Total: 1, Done: 1}, ChildList: []domain.Task{kid}}, domain.SurfaceAPI)
	counts, _ := got["child_counts"].(map[string]any)
	if counts["total"] != 1 || counts["done"] != 1 || got["closable"] != true {
		t.Errorf("counts %v closable %v", got["child_counts"], got["closable"])
	}
	if list, _ := got["children"].([]map[string]any); len(list) != 1 || list[0]["key"] != "ERG-2" || list[0]["status"] != "done" {
		t.Errorf("children %v", got["children"])
	}
	if plain := transport.TaskWithJSON(ops.TaskWith{}, domain.SurfaceAPI); plain["child_counts"] != nil || plain["children"] != nil {
		t.Errorf("a task with no children: %v", plain)
	}
}

func TestDecodeInheritTakesAListOfNames(t *testing.T) {
	raw := map[string]json.RawMessage{"inherit": json.RawMessage(`["tags","lane"]`), "title": json.RawMessage(`"t"`)}
	if got, err := transport.DecodeInherit(raw); err != nil || len(got) != 2 || raw["inherit"] != nil {
		t.Errorf("got %v %v; left %v", got, err, raw)
	}
	if got, err := transport.DecodeInherit(raw); err != nil || got != nil {
		t.Errorf("no inherit: %v %v", got, err)
	}
	_, err := transport.DecodeInherit(map[string]json.RawMessage{"inherit": json.RawMessage(`"tags"`)})
	if r, ok := domain.RefusalOf(err); !ok || r.Fields[0].Field != "inherit" || r.Fields[0].Code != domain.FieldWrongType {
		t.Errorf("a string: %v", err)
	}
}
