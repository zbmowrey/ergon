package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCheckInputRefusesFieldsTheCallerMayNotWrite(t *testing.T) {
	err := domain.CheckInput(domain.Input{"title": "", "status": "done", "version": int64(9)}, domain.WriterProducer)
	r, ok := domain.RefusalOf(err)
	if !ok || r.Code != domain.CodeFieldNotWritable || names(r.Fields) != "status version" {
		t.Fatalf("want field_not_writable naming status and version, got %v", err)
	}
	err = domain.CheckInput(domain.Input{"goal": "g"}, domain.WriterConsumer)
	if r, ok = domain.RefusalOf(err); !ok || r.Code != domain.CodeFieldNotWritable || names(r.Fields) != "goal" {
		t.Fatalf("a Consumer never edits the contract: got %v", err)
	}
}

func TestCheckInputNamesEveryBadValue(t *testing.T) {
	in := domain.Input{"zeta": 1, "title": "", "effort": int64(9), "alpha": 2, "goal": "fine"}
	r, ok := domain.RefusalOf(domain.CheckInput(in, domain.WriterObserver))
	if !ok || r.Code != domain.CodeValidationFailed || names(r.Fields) != "alpha zeta title effort" {
		t.Fatalf("want validation_failed naming alpha zeta title effort, got %v", r)
	}
	if err := domain.CheckInput(domain.Input{"title": "t", "lane": nil}, domain.WriterProducer); err != nil {
		t.Fatalf("a valid input was refused: %v", err)
	}
}

func TestSetFieldsReportsWhatChangedAndNothingForANoOp(t *testing.T) {
	task := domain.Task{Title: "old", Tags: []string{"a"}, Custom: json.RawMessage("{}")}
	changed, err := domain.SetFields(&task, domain.Input{"title": "new", "tags": []string{"A"}, "goal": "g", "risk": "low"}, domain.WriterProducer)
	if err != nil || joined(changed) != "title risk goal" || task.Title != "new" || *task.Goal != "g" {
		t.Fatalf("SetFields = %v, %v; task %+v", changed, err, task)
	}
	changed, err = domain.SetFields(&task, domain.Input{"title": "new", "goal": "g", "tags": []string{"a"}, "risk": "low"}, domain.WriterProducer)
	if err != nil || len(changed) != 0 {
		t.Fatalf("the same values again changed %v (%v)", changed, err)
	}
	if changed, err = domain.SetFields(&task, domain.Input{"goal": nil, "risk": nil}, domain.WriterProducer); joined(changed) != "risk goal" || task.Goal != nil || task.Risk != nil || err != nil {
		t.Fatalf("null clears a field: %v, %v, %v", changed, task.Goal, err)
	}
}

func TestSetFieldsLeavesTheTaskAsItWasOnARefusal(t *testing.T) {
	task := domain.Task{Title: "keep"}
	if _, err := domain.SetFields(&task, domain.Input{"title": "new", "effort": int64(6)}, domain.WriterProducer); err == nil {
		t.Fatal("a bad effort was accepted")
	}
	if task.Title != "keep" || task.Effort != nil {
		t.Fatalf("a refused input changed the task: %+v", task)
	}
}

func TestVersionGoesUpByOneForAChangeAndNotForMetaFields(t *testing.T) {
	before := domain.Task{Title: "t", Version: 4, LastEventSeq: 10}
	after := before
	after.LastEventSeq, after.Version = 11, 99
	if got := domain.NextVersion(&before, &after); got != 4 {
		t.Errorf("only meta fields moved: NextVersion = %d, want 4", got)
	}
	after.Title = "t2"
	if got := domain.NextVersion(&before, &after); got != 5 {
		t.Errorf("the title changed: NextVersion = %d, want 5", got)
	}
}

func TestCheckVersionRefusesAStaleWrite(t *testing.T) {
	stale, current := int64(3), int64(4)
	r, ok := domain.RefusalOf(domain.CheckVersion(4, &stale))
	if !ok || r.Code != domain.CodeVersionConflict || r.Version != 4 {
		t.Fatalf("want version_conflict carrying version 4, got %v", r)
	}
	if domain.CheckVersion(4, &current) != nil || domain.CheckVersion(4, nil) != nil {
		t.Fatal("a current or absent expected version was refused")
	}
}

func TestDefaultsAreTheDocsAndNothingElse(t *testing.T) {
	want := map[string]string{
		"type": "task", "tags": "[]", "priority": "normal", "requires_approval": "false",
		"review_required": "false", "custom": "{}",
	}
	for _, f := range domain.TaskFields() {
		if f.Default == nil {
			if _, listed := want[f.Name]; listed {
				t.Errorf("%s has no default", f.Name)
			}
			continue
		}
		b, err := json.Marshal(f.Default)
		if err != nil {
			t.Fatalf("%s default: %v", f.Name, err)
		}
		if string(b) != want[f.Name] && string(b) != `"`+want[f.Name]+`"` {
			t.Errorf("%s default = %s, want %s", f.Name, b, want[f.Name])
		}
		if f.Check(f.Default) != nil {
			t.Errorf("%s default fails its own rule", f.Name)
		}
	}
}

func names(fields []domain.FieldProblem) string {
	s := make([]string, len(fields))
	for i, f := range fields {
		s[i] = f.Field
	}
	return joined(s)
}
