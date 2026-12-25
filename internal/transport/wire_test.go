package transport_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestTaskJSONNamesEveryFieldAndSendsNulls(t *testing.T) {
	due := time.Date(2026, 12, 12, 9, 0, 0, 1500, time.FixedZone("x", 3600))
	parent := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	task := domain.Task{Title: "t", Status: domain.StatusInbox, DueAt: &due, ParentID: &parent, Tags: []string{"a"}, Custom: json.RawMessage(`{"k":1}`)}
	got := transport.TaskJSON(task)
	if len(got) != len(domain.TaskFields()) {
		t.Errorf("%d members, the table has %d fields", len(got), len(domain.TaskFields()))
	}
	for name, want := range map[string]any{
		"title": "t", "status": "inbox", "due_at": "2026-12-12T08:00:00.000001Z", "parent_id": parent.String(), "description": nil,
	} {
		if v, ok := got[name]; !ok || v != want {
			t.Errorf("%s: %v (present %v), want %v", name, v, ok, want)
		}
	}
	compact := transport.Compact(got)
	if _, ok := compact["description"]; ok {
		t.Error("Compact kept a null")
	}
	if tags, ok := compact["tags"].([]string); !ok || len(tags) != 1 {
		t.Errorf("Compact dropped tags: %v", compact["tags"])
	}
}

func TestEventJSONNamesTheFieldsOfAnEvent(t *testing.T) {
	to, version := domain.StatusInbox, int64(1)
	e := domain.Event{Seq: 7, Action: "task.create", Entity: domain.EntityTask, ToStatus: &to, TaskVersion: &version}
	got := transport.EventJSON(e)
	for name, want := range map[string]any{"seq": int64(7), "to_status": "inbox", "task_version": int64(1), "from_status": nil, "reason": nil} {
		if v, ok := got[name]; !ok || v != want {
			t.Errorf("%s: %v (present %v), want %v", name, v, ok, want)
		}
	}
	if changes, ok := got["changes"].([]domain.Change); !ok || changes == nil {
		t.Errorf("changes: %#v, want an empty list", got["changes"])
	}
}

func TestDecodeTaskInputReadsEachKind(t *testing.T) {
	raw := map[string]json.RawMessage{
		"title": json.RawMessage(`"a"`), "effort": json.RawMessage("3"), "reversible": json.RawMessage("true"),
		"due_at": json.RawMessage(`"2026-12-12T09:00:00Z"`), "parent_id": json.RawMessage(`"00000000-0000-7000-8000-000000000001"`),
		"lane": json.RawMessage(`"build"`), "tags": json.RawMessage(`["x"]`), "custom": json.RawMessage(`{"k":1}`),
		"description": json.RawMessage("null"), "nope": json.RawMessage("1"),
	}
	in, err := transport.DecodeTaskInput(raw)
	if err != nil {
		t.Fatal(err)
	}
	if in["effort"] != int64(3) || in["reversible"] != true || in["lane"] != "build" || in["description"] != nil {
		t.Errorf("decoded %v", in)
	}
	if _, ok := in["due_at"].(time.Time); !ok {
		t.Errorf("due_at %T", in["due_at"])
	}
	if _, ok := in["parent_id"].(uuid.UUID); !ok {
		t.Errorf("parent_id %T", in["parent_id"])
	}
	if _, ok := in["nope"]; !ok {
		t.Error("an unknown name was dropped; the core must see it to refuse it")
	}
}

func TestDecodeTaskInputNamesEveryValueOfTheWrongType(t *testing.T) {
	_, err := transport.DecodeTaskInput(map[string]json.RawMessage{
		"effort": json.RawMessage("1.5"), "due_at": json.RawMessage(`"soon"`), "parent_id": json.RawMessage("7"),
		"custom": json.RawMessage("[]"), "title": json.RawMessage("1"),
	})
	ref, ok := domain.RefusalOf(err)
	if !ok || ref.Code != domain.CodeValidationFailed || len(ref.Fields) != 5 {
		t.Fatalf("%v", err)
	}
	if ref.Fields[0].Field != "custom" || ref.Fields[0].Problem != "must be of type json" {
		t.Errorf("first problem %+v (sorted by name)", ref.Fields[0])
	}
}

// A whole number past int64 is refused as out_of_range, like one just over the field's bound, in
// every whole-number field a Producer writes (ERG-2321).
func TestAWholeNumberPastInt64IsOutOfRange(t *testing.T) {
	for _, f := range domain.TaskFields() {
		if f.Kind != domain.KindInt || !f.WritableBy(domain.WriterProducer) {
			continue
		}
		for _, v := range []string{"99999999999999999999", "-99999999999999999999"} {
			in, err := transport.DecodeTaskInput(map[string]json.RawMessage{f.Name: json.RawMessage(v)})
			if err == nil {
				err = domain.CheckInput(in, domain.WriterProducer)
			}
			ref, ok := domain.RefusalOf(err)
			if !ok || len(ref.Fields) != 1 || ref.Fields[0].Field != f.Name || ref.Fields[0].Code != domain.FieldOutOfRange {
				t.Errorf("%s = %s: %v, want out_of_range", f.Name, v, err)
			}
		}
	}
}

func TestDecodeTaskInputAsksForTheZoneOfATimeWithout(t *testing.T) {
	for _, v := range []string{"2026-12-20T09:00:00", "2026-12-20T09:00:00.5", "2026-12-20 09:00:00", "2026-12-20T09:00", "2026-12-20"} {
		_, err := transport.DecodeTaskInput(map[string]json.RawMessage{"due_at": json.RawMessage(`"` + v + `"`)})
		ref, ok := domain.RefusalOf(err)
		if !ok || ref.Code != domain.CodeValidationFailed || len(ref.Fields) != 1 {
			t.Fatalf("%s: %v", v, err)
		}
		if p := ref.Fields[0]; p.Field != "due_at" || p.Code != domain.FieldMalformed || !strings.Contains(p.Problem, "time zone") {
			t.Errorf("%s: %+v, want malformed asking for a time zone", v, p)
		}
	}
	for _, v := range []string{"2026-12-20T09:00:00Z", "2026-12-20T09:00:00-05:00", "2026-12-20T09:00:00.123+09:00"} {
		if _, err := transport.DecodeTaskInput(map[string]json.RawMessage{"not_before": json.RawMessage(`"` + v + `"`)}); err != nil {
			t.Errorf("%s refused: %v", v, err)
		}
	}
}

func TestTaskURLIsTheDetailPaneUnderAppURL(t *testing.T) {
	for _, base := range []string{"https://ergon.example", "https://ergon.example/"} {
		if got := transport.TaskURL(base, "ERG-7"); got != "https://ergon.example/t/ERG-7" {
			t.Errorf("TaskURL(%q): %q", base, got)
		}
	}
	if got := transport.TaskURL("", "ERG-7"); got != "/t/ERG-7" {
		t.Errorf("with no APP_URL: %q, want a link relative to the host", got)
	}
}
