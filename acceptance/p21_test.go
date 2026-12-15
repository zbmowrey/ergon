package acceptance_test

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// P-21: set when work may start and when it is due (docs/requirements/producer.md). Criterion 1's
// "shown in the reader's zone" is the detail pane's (O-03, phase 5; P2-e): here both times read
// back in UTC through task.get. Each criterion runs through REST and MCP as P-14's Producer agent
// (producerFor): the owner's writes are at their rate already.

// createOver files a task over one surface as the Producer agent: "" and the task's id, or the
// refusal's code and answer.
func createOver(t *testing.T, surface string, args map[string]any) (string, map[string]any) {
	t.Helper()
	return createAs(t, producerFor(t), surface, args)
}

// createAs files a task over one surface as the holder of secret: "" and the task (REST) or the
// tool's TaskRef (MCP), or the refusal's code and body.
func createAs(t *testing.T, secret, surface string, args map[string]any) (string, map[string]any) {
	t.Helper()
	return postOver(t, secret, surface, post{path: "/tasks", tool: "task_create", member: "task"}, args)
}

// post is a write that answers 201 on REST, and the tool and the member of its result that holds
// the same row on MCP.
type post struct{ path, tool, member string }

// postOver sends a 201 write over one surface as the holder of secret: "" and the row, or the
// refusal's code and body.
func postOver(t *testing.T, secret, surface string, p post, args map[string]any) (string, map[string]any) {
	t.Helper()
	if surface == "rest" {
		status, body := apiAs(t, secret, http.MethodPost, p.path, args)
		if status == http.StatusCreated {
			return "", body
		}
		return str(body["code"]), body
	}
	out, code := tool(t, mcpSessionAs(t, secret), p.tool, args)
	if row, ok := out[p.member].(map[string]any); ok && code == "" {
		return "", row
	}
	return code, out
}

func timesTask(t *testing.T, id string) map[string]any {
	t.Helper()
	code, body := apiAs(t, producerFor(t), http.MethodGet, "/tasks/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("task.get: %d %v", code, body)
	}
	return body
}

func TestP21_AC1_BothTimesWithAZoneAreStoredInUTC(t *testing.T) {
	want := map[string]string{"not_before": "2026-12-19T14:30:00Z", "due_at": "2026-12-20T08:00:00Z"}
	for _, s := range []string{"rest", "mcp"} {
		// On create: a western and an eastern offset.
		code, task := createOver(t, s, map[string]any{"title": unique("P21 AC1"), "not_before": "2026-12-19T09:30:00-05:00", "due_at": "2026-12-20T17:00:00+09:00"})
		if code != "" {
			t.Fatalf("%s: task.create refused: %s %v", s, code, task)
		}
		checkTimes(t, s+" create", timesTask(t, str(task["id"])), want)
		// On update: the same instants, written in other zones.
		code, task = createOver(t, s, map[string]any{"title": unique("P21 AC1 update")})
		if code != "" {
			t.Fatalf("%s: task.create refused: %s %v", s, code, task)
		}
		id := str(task["id"])
		if code, out := updateAsOver(t, producerFor(t), s, id, map[string]any{"expected_version": 1, "not_before": "2026-12-19T15:30:00+01:00", "due_at": "2026-12-20T08:00:00Z"}); code != "" {
			t.Fatalf("%s: task.update refused: %s %v", s, code, out)
		}
		checkTimes(t, s+" update", timesTask(t, id), want)
	}
}

func checkTimes(t *testing.T, where string, task map[string]any, want map[string]string) {
	t.Helper()
	for name, w := range want {
		got, _ := task[name].(string)
		at, err := time.Parse(time.RFC3339Nano, got)
		if wantAt, _ := time.Parse(time.RFC3339, w); err != nil || !at.Equal(wantAt) || !strings.HasSuffix(got, "Z") {
			t.Errorf("%s: %s is %v, want %s in UTC", where, name, task[name], w)
		}
	}
}

func TestP21_AC2_ADueTimeBeforeTheNotBeforeTimeIsRefused(t *testing.T) {
	producerFor(t) // made before the count below: making it writes two events (actor.save, credential.issue)
	for _, s := range []string{"rest", "mcp"} {
		before := highWater(t)
		code, out := createOver(t, s, map[string]any{"title": unique("P21 AC2"), "not_before": "2026-12-20T10:00:00Z", "due_at": "2026-12-20T09:59:59Z"})
		refusedNaming(t, s+" create", code, out, "out_of_range")
		if after := highWater(t); after != before {
			t.Errorf("%s create: %d events written; want none", s, after-before)
		}
		// On update: the task holds a not-before time, and the due time sent alone is earlier.
		code, task := createOver(t, s, map[string]any{"title": unique("P21 AC2 update"), "not_before": "2026-12-20T10:00:00Z"})
		if code != "" {
			t.Fatalf("%s: task.create refused: %s %v", s, code, task)
		}
		id := str(task["id"])
		code, out = updateAsOver(t, producerFor(t), s, id, map[string]any{"expected_version": 1, "due_at": "2026-12-20T04:00:00-05:00"})
		refusedNaming(t, s+" update", code, out, "out_of_range")
		if got := timesTask(t, id); got["due_at"] != nil || num(got["version"]) != 1 {
			t.Errorf("%s update: the task changed: %v", s, got)
		}
		// A due time equal to the not-before time is accepted.
		if code, out := updateAsOver(t, producerFor(t), s, id, map[string]any{"expected_version": 1, "due_at": "2026-12-20T10:00:00Z"}); code != "" {
			t.Errorf("%s: a due time equal to not_before was refused: %s %v", s, code, out)
		}
	}
}

func TestP21_AC3_ATimeWithNoZoneIsRefusedAndTheErrorAsksForOne(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		code, out := createOver(t, s, map[string]any{"title": unique("P21 AC3"), "due_at": "2026-12-20T09:00:00"})
		refusedNaming(t, s+" create", code, out, "malformed")
		if j := toJSON(t, out); !strings.Contains(j, "time zone") {
			t.Errorf("%s: the refusal does not ask for a zone: %s", s, j)
		}
		code, task := createOver(t, s, map[string]any{"title": unique("P21 AC3 update")})
		if code != "" {
			t.Fatalf("%s: task.create refused: %s %v", s, code, task)
		}
		code, out = updateAsOver(t, producerFor(t), s, str(task["id"]), map[string]any{"expected_version": 1, "not_before": "2026-12-20 09:00:00"})
		if code != "validation_failed" || !strings.Contains(toJSON(t, out), "time zone") {
			t.Errorf("%s update: %s %v, want validation_failed asking for a time zone", s, code, out)
		}
	}
}

// refusedNaming: the write was refused validation_failed with a problem of fieldCode.
func refusedNaming(t *testing.T, where, code string, out map[string]any, fieldCode string) {
	t.Helper()
	if code != "validation_failed" {
		t.Fatalf("%s: %q %v, want validation_failed", where, code, out)
	}
	if j := toJSON(t, out); !strings.Contains(j, `"code":"`+fieldCode+`"`) {
		t.Errorf("%s: no %s problem in %s", where, fieldCode, j)
	}
}
