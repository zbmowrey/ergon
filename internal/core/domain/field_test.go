package domain_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The field table of docs/02-domain-model.md section 4, typed from the doc: section, name,
// type, null rule, writers and limit. Limits are those of 02#18 and decision W2-10b.
func docFields() []string {
	return []string{
		"4.1 id uuid req S 0", "4.1 number int req S 0", "4.1 key text req S 500",
		"4.1 title text req P 200", "4.1 description markdown null P 65536", "4.1 type enum(task_type) req P 0",
		"4.1 external_ref text null* P 500",
		"4.2 created_by ref(actor) req S 0", "4.2 source_kind enum(source_kind) null P 0",
		"4.2 source_ref text null P 500", "4.2 source_url text null P 500", "4.2 owner_words markdown null* P 65536",
		"4.3 tags set<text> req P 30", "4.3 project text null P 500", "4.3 repo text null P 500", "4.3 area text null P 500",
		"4.4 status enum(status) req S 0", "4.4 status_reason enum(status_reason) null S 0",
		"4.4 status_note text null PCO 500", "4.4 blocked_on text null* PC 500",
		"4.4 resume_status enum(status) null* S 0", "4.4 resolution enum(resolution) null* S 0",
		"4.4 priority enum(priority) req P 0", "4.4 ordinal text req S 500", "4.4 version int req S 0",
		"4.5 effort int null P 5", "4.5 impact int null P 5", "4.5 confidence int null P 5",
		"4.5 risk enum(risk) null P 0", "4.5 reversible bool null P 0", "4.5 expected_minutes int null P 525600",
		"4.6 lane ref(lane) null* P 500", "4.6 reasoning_effort enum(reasoning_effort) null P 0",
		"4.6 agent_kind text null P 500", "4.6 requires_approval bool req P 0", "4.6 approved_at time null S 0",
		"4.6 approved_by ref(actor) null S 0", "4.6 review_required bool req P 0",
		"4.7 goal markdown null P 65536", "4.7 scope markdown null P 65536", "4.7 allowed_changes markdown null P 65536",
		"4.7 verification markdown null P 65536", "4.7 prohibited markdown null P 65536",
		"4.7 data_handling markdown null P 65536", "4.7 known_context markdown null P 65536",
		"4.7 deliverable markdown null P 65536", "4.7 escalation markdown null P 65536",
		"4.8 parent_id ref(task) null P 0", "4.8 current_attempt_id ref(attempt) null* S 0",
		"4.8 attempt_count int req S 0", "4.8 result_attempt_id ref(attempt) null* S 0",
		"4.8 last_event_seq int req S 0",
		"4.9 created_at time req S 0", "4.9 updated_at time req S 0", "4.9 last_activity_at time req S 0",
		"4.9 status_changed_at time req S 0", "4.9 first_ready_at time null S 0", "4.9 ready_at time null S 0",
		"4.9 first_claimed_at time null S 0", "4.9 first_started_at time null S 0", "4.9 closed_at time null* S 0",
		"4.9 due_at time null P 0", "4.9 not_before time null P 0", "4.9 deleted_at time null S 0",
		"4.10 custom json req P 16384",
	}
}

func describe(f domain.Field) string {
	kind := string(f.Kind)
	if f.Of != "" {
		kind += "(" + f.Of + ")"
	}
	w := ""
	for _, x := range []struct {
		w domain.Writer
		s string
	}{{domain.WriterProducer, "P"}, {domain.WriterConsumer, "C"}, {domain.WriterObserver, "O"}, {domain.WriterSystem, "S"}} {
		if f.Writers&x.w != 0 {
			w += x.s
		}
	}
	return strings.Join([]string{f.Section, f.Name, kind, string(f.Null), w, strconv.FormatInt(f.Max, 10)}, " ")
}

func TestFieldTableIsTheTaskOfTheDomainModel(t *testing.T) {
	want, got := docFields(), domain.TaskFields()
	if len(got) != len(want) {
		t.Fatalf("the table has %d fields, 02#4 has %d", len(got), len(want))
	}
	for i, f := range got {
		if d := describe(f); d != want[i] {
			t.Errorf("field %d: table %q, doc %q", i, d, want[i])
		}
		if named, ok := domain.FieldNamed(f.Name); !ok || named.Name != f.Name {
			t.Errorf("FieldNamed(%s) = %v, %v", f.Name, named.Name, ok)
		}
	}
	if _, ok := domain.FieldNamed("colour"); ok {
		t.Error("FieldNamed found a field 02#4 does not have")
	}
}

// sample returns a valid value for f, and one just over its limit (nil when it has none).
func sample(f domain.Field) (good, over any) {
	switch f.Kind {
	case domain.KindText:
		return "x", strings.Repeat("é", int(f.Max)+1)
	case domain.KindMarkdown:
		return "line one\nline two", strings.Repeat("x", int(f.Max)+1)
	case domain.KindEnum:
		e, _ := domain.EnumNamed(f.Of)
		return e.Values[len(e.Values)-1], nil
	case domain.KindInt:
		if f.Max == 0 {
			return f.Min + 7, nil
		}
		return f.Max, f.Max + 1
	case domain.KindBool:
		return true, nil
	case domain.KindTime:
		return time.Date(2026, 12, 12, 1, 2, 3, 4567, time.FixedZone("x", 3600)), nil
	case domain.KindUUID:
		return uuid.MustParse("01900000-0000-7000-8000-000000000001"), nil
	case domain.KindRef:
		if f.Of == "lane" {
			return "opus", strings.Repeat("l", int(f.Max)+1)
		}
		return uuid.MustParse("01900000-0000-7000-8000-000000000002"), nil
	case domain.KindTextSet:
		over := make([]string, f.Max+1)
		for i := range over {
			over[i] = "t" + strconv.Itoa(i)
		}
		return []string{"Bug", "area:core", "bug"}, over
	case domain.KindJSON:
		return json.RawMessage(`{"k":[1,2]}`), json.RawMessage(`{"k":"` + strings.Repeat("x", int(f.Max)) + `"}`)
	}
	return nil, nil
}

func TestEveryFieldTakesAValidValueAndGivesItBack(t *testing.T) {
	for _, f := range domain.TaskFields() {
		var task domain.Task
		good, _ := sample(f)
		if err := f.Set(&task, good); err != nil {
			t.Errorf("%s: Set(%v) = %v", f.Name, good, err)
			continue
		}
		if got := f.Get(&task); !gaveBack(good, got) {
			t.Errorf("%s: Set(%v) then Get = %v", f.Name, good, got)
		}
	}
}

// gaveBack reports whether got is what a field stores for good: times in UTC to the
// microsecond, a tag set lower case, sorted and once each, anything else as it was.
func gaveBack(good, got any) bool {
	switch want := good.(type) {
	case time.Time:
		g, ok := got.(time.Time)
		return ok && g.Equal(domain.StorageTime(want)) && g.Location() == time.UTC && g.Nanosecond()%1000 == 0
	case []string:
		g, ok := got.([]string)
		return ok && strings.Join(g, ",") == "area:core,bug"
	case json.RawMessage:
		g, ok := got.(json.RawMessage)
		return ok && string(g) == string(want)
	}
	return got == good
}

func TestEveryFieldKeepsItsNullRuleTypeAndLimit(t *testing.T) {
	for _, f := range domain.TaskFields() {
		if p := f.Check(nil); (p == nil) != (f.Null != domain.NullNever) {
			t.Errorf("%s: Check(nil) = %v with null rule %s", f.Name, p, f.Null)
		}
		if p := f.Check(struct{}{}); p == nil || p.Field != f.Name || !strings.Contains(p.Problem, "type") {
			t.Errorf("%s: a value of the wrong type passed: %v", f.Name, p)
		}
		good, over := sample(f)
		if p := f.Check(good); p != nil {
			t.Errorf("%s: Check(%v) = %v", f.Name, good, p)
		}
		if over != nil {
			if p := f.Check(over); p == nil {
				t.Errorf("%s: a value over the limit %d passed", f.Name, f.Max)
			}
		}
	}
}

func TestCheckRefusesTheValuesNoFieldTakes(t *testing.T) {
	field := func(name string) domain.Field {
		f, _ := domain.FieldNamed(name)
		return f
	}
	cases := []struct {
		field string
		value any
		want  string
	}{
		{"title", "", "empty"},
		{"title", "  ", "empty"},
		{"title", "two\nlines", "one line"},
		{"title", "bad \xff", "UTF-8"},
		{"title", "a\x00b", "NUL"},
		{"description", "a\x00b", "NUL"},
		{"description", "", "empty"},
		{"type", "epic", "not a value of task_type"},
		{"effort", int64(0), "from 1 to 5 (1 minutes"},
		{"version", int64(0), "at least 1"},
		{"impact", int64(9), "5 changes how the owner works"},
		{"confidence", int64(0), "1 a guess, 5 sure"},
		{"expected_minutes", int64(0), "from 1 to 525600 (whole minutes"},
		{"expected_minutes", int64(525601), "from 1 to 525600"},
		{"expected_minutes", int64(9223372036854775807), "from 1 to 525600"},
		{"due_at", time.Time{}, "zero time"},
		{"parent_id", uuid.Nil, "nil id"},
		{"tags", []string{"-lead"}, "tag 0"},
		{"tags", []string{"ok", "has space"}, "tag 1"},
		{"tags", []string{strings.Repeat("t", domain.TagMax+1)}, "tag 0"},
		{"custom", json.RawMessage("[1]"), "JSON object"},
		{"custom", json.RawMessage("null"), "JSON object"},
		{"custom", json.RawMessage("{"), "JSON object"},
	}
	for _, c := range cases {
		p := field(c.field).Check(c.value)
		if p == nil || !strings.Contains(p.Problem, c.want) {
			t.Errorf("%s: Check(%q) = %v, want a problem saying %q", c.field, c.value, p, c.want)
		}
	}
	if err := field("effort").Set(&domain.Task{}, int64(6)); err == nil {
		t.Error("Set wrote a value its rule refuses")
	}
	if p := field("tags").Check([]string{"A", "a"}); p != nil {
		t.Errorf("tags differing only in case are one tag: %v", p)
	}
}

func TestWritableByFollowsTheWritesColumn(t *testing.T) {
	cases := []struct {
		field         string
		p, c, o, s, n bool
	}{
		{"title", true, false, true, false, false},
		{"status", false, false, false, false, false},
		{"status_note", true, true, true, false, false},
		{"blocked_on", true, true, true, false, false},
		{"version", false, false, false, false, false},
	}
	for _, c := range cases {
		f, _ := domain.FieldNamed(c.field)
		got := []bool{
			f.WritableBy(domain.WriterProducer), f.WritableBy(domain.WriterConsumer),
			f.WritableBy(domain.WriterObserver), f.WritableBy(domain.WriterSystem), f.WritableBy(0),
		}
		if want := []bool{c.p, c.c, c.o, c.s, c.n}; !slices.Equal(got, want) {
			t.Errorf("%s: WritableBy P C O S none = %v, want %v", c.field, got, want)
		}
	}
}

// P-06 criterion 3: an unknown type is refused, and the problem lists the allowed types.
func TestAnUnknownTypeListsTheAllowedTypes(t *testing.T) {
	f, _ := domain.FieldNamed("type")
	p := f.Check("epic")
	if p == nil || p.Code != domain.FieldNotAllowed || !strings.HasSuffix(p.Problem, "one of task, bug, research, chore, decision, group") {
		t.Fatalf("type epic: %+v", p)
	}
}
