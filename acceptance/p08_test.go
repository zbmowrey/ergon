package acceptance_test

import (
	"net/http"
	"strings"
	"testing"
)

// P-08: estimate effort, impact, confidence and reversibility (docs/requirements/producer.md). Each
// criterion runs through REST and through MCP, as the shared Producer agent of P-14 (the owner's
// writes are near their rate already).

// estimator is the shared Producer agent of P-14 (producerFor): a new agent would spend two more of the
// owner's writes, and the suite is at the edge of 300 a minute.
func estimator(t *testing.T) string {
	t.Helper()
	return producerFor(t)
}

// estimateFields are the six of 02#4.5.
var estimateFields = []string{"effort", "impact", "confidence", "risk", "reversible", "expected_minutes"}

func fileToEstimate(t *testing.T, title string) string {
	t.Helper()
	code, body := apiAs(t, estimator(t), http.MethodPost, "/tasks", map[string]any{"title": title, "project": "p08"})
	if code != http.StatusCreated {
		t.Fatalf("task.create: %d %v", code, body)
	}
	return str(body["id"])
}

func estimated(t *testing.T, id string) map[string]any {
	t.Helper()
	code, body := apiAs(t, estimator(t), http.MethodGet, "/tasks/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("task.get: %d %v", code, body)
	}
	return body
}

// refusedProblem is the problem text the refusal gives for field ("" when it names no such field).
func refusedProblem(out map[string]any, field string) string {
	list, _ := out["errors"].([]any)
	if details, ok := out["details"].(map[string]any); ok {
		list, _ = details["fields"].([]any)
	}
	for _, e := range list {
		if m, _ := e.(map[string]any); m["field"] == field {
			return str(m["problem"]) + str(m["message"]) + str(m["message"])
		}
	}
	return ""
}

func TestP08_AC1_ValuesOnTheScalesAreStoredAndShownWithTheirScale(t *testing.T) {
	status, meta := api(t, http.MethodGet, "/meta", nil, "")
	fields, _ := meta["fields"].(map[string]any)
	for _, f := range []string{"effort", "impact", "confidence"} {
		r, _ := fields[f].(map[string]any)
		if status != http.StatusOK || num(r["min"]) != 1 || num(r["max"]) != 5 {
			t.Errorf("meta shows %s as %v; want its scale 1 to 5", f, r)
		}
	}
	if r, _ := fields["risk"].(map[string]any); r["of"] != "risk" {
		t.Errorf("meta shows risk as %v; want the enum risk", r)
	}
	for _, s := range []string{"rest", "mcp"} {
		id := fileToEstimate(t, unique("P08 AC1"))
		set := map[string]any{"expected_version": 1, "effort": 3, "impact": 5, "confidence": 1, "risk": "high", "reversible": false, "expected_minutes": 45}
		if code, out := updateAsOver(t, estimator(t), s, id, set); code != "" {
			t.Fatalf("%s: estimates refused: %s %v", s, code, out)
		}
		got := estimated(t, id)
		for f, want := range map[string]any{"effort": 3.0, "impact": 5.0, "confidence": 1.0, "risk": "high", "reversible": false, "expected_minutes": 45.0} {
			if got[f] != want {
				t.Errorf("%s: %s is %v; want %v", s, f, got[f], want)
			}
		}
	}
}

func TestP08_AC2_AValueOutsideItsScaleIsRefusedAndTheErrorGivesTheScale(t *testing.T) {
	cases := []struct {
		field string
		value any
		want  []string
	}{
		{"effort", 0, []string{"from 1 to 5", "should be split"}},
		{"effort", 6, []string{"from 1 to 5", "should be split"}},
		{"impact", 6, []string{"from 1 to 5", "changes how the owner works"}},
		{"confidence", 0, []string{"from 1 to 5", "sure"}},
		{"expected_minutes", 0, []string{"from 1 to 525600", "minutes"}},
		{"expected_minutes", 525601, []string{"from 1 to 525600", "minutes"}},
		{"risk", "extreme", []string{"low", "medium", "high"}},
	}
	for _, s := range []string{"rest", "mcp"} {
		id := fileToEstimate(t, unique("P08 AC2"))
		for _, c := range cases {
			code, out := updateAsOver(t, estimator(t), s, id, map[string]any{"expected_version": 1, c.field: c.value})
			problem := refusedProblem(out, c.field)
			if code != "validation_failed" {
				t.Errorf("%s: %s=%v answered %q %v; want validation_failed", s, c.field, c.value, code, out)
			}
			for _, w := range c.want {
				if !strings.Contains(problem, w) {
					t.Errorf("%s: %s=%v: the error says %q; want the scale (%q)", s, c.field, c.value, problem, w)
				}
			}
		}
		if got := estimated(t, id); num(got["version"]) != 1 {
			t.Errorf("%s: a refused estimate changed the task: %v", s, got)
		}
	}
}

func TestP08_AC3_ATaskWithNoEstimatesShowsNullNeverZero(t *testing.T) {
	id := fileToEstimate(t, unique("P08 AC3"))
	got := estimated(t, id)
	for _, f := range estimateFields {
		if v, present := got[f]; !present || v != nil {
			t.Errorf("REST: %s is %v (present %t); want null", f, v, present)
		}
	}
	out, code := tool(t, mcpSessionAs(t, estimator(t)), "task_get", map[string]any{"task": id})
	if code != "" {
		t.Fatalf("task_get: %s %v", code, out)
	}
	for _, f := range estimateFields {
		if v, present := out[f]; present {
			t.Errorf("MCP: %s is %v; want it left out (not estimated)", f, v)
		}
	}
	for _, s := range []string{"rest", "mcp"} {
		clearsToNull(t, s)
	}
}

// clearsToNull sets an effort, then sends null: the task is "not estimated" again.
func clearsToNull(t *testing.T, surface string) {
	t.Helper()
	id := fileToEstimate(t, unique("P08 AC3 clear"))
	for version, effort := range []any{2, nil} {
		args := map[string]any{"expected_version": version + 1, "effort": effort}
		if code, o := updateAsOver(t, estimator(t), surface, id, args); code != "" {
			t.Fatalf("%s: effort %v refused: %s %v", surface, effort, code, o)
		}
	}
	if v, present := estimated(t, id)["effort"]; !present || v != nil {
		t.Errorf("%s: a cleared effort is %v; want null", surface, v)
	}
}

// estimateStep is one change of effort: the value sent, the value the event shows as before, the reason.
type estimateStep struct {
	value      int
	wantBefore any
	reason     string
}

func TestP08_AC4_AChangedEstimateKeepsItsEarlierValueAndReasonInTheHistory(t *testing.T) {
	steps := []estimateStep{{2, nil, "first guess: a small fix"}, {4, 2.0, "the fix touches three services"}}
	for _, s := range []string{"rest", "mcp"} {
		id := fileToEstimate(t, unique("P08 AC4"))
		before := highWater(t)
		for i, st := range steps {
			args := map[string]any{"expected_version": i + 1, "effort": st.value, "reason": st.reason}
			if code, out := updateAsOver(t, estimator(t), s, id, args); code != "" {
				t.Fatalf("%s: effort %d refused: %s %v", s, st.value, code, out)
			}
		}
		if seen := stepsInHistory(t, id, before, steps); seen != len(steps) {
			t.Errorf("%s: the history holds %d of the %d estimate changes with their earlier value and reason", s, seen, len(steps))
		}
		if got := estimated(t, id); got["effort"] != 4.0 {
			t.Errorf("%s: effort is %v; want the latest, 4", s, got["effort"])
		}
	}
}

// stepsInHistory counts the steps that the task's events after seq show with value, earlier value and reason.
func stepsInHistory(t *testing.T, id string, seq int64, steps []estimateStep) int {
	t.Helper()
	var seen int
	for _, e := range eventsAfter(t, seq, 200) {
		for _, st := range steps {
			if e["task_id"] == id && e["reason"] == st.reason && hasChange(e, "effort", st.wantBefore, float64(st.value)) {
				seen++
			}
		}
	}
	return seen
}
