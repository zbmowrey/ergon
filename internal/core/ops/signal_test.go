package ops_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// TestSignalIsTheAllowList: a signal carries the four fields of E-8 and nothing else (RT-03,
// RT-E1). A field added to Signal fails here first.
func TestSignalIsTheAllowList(t *testing.T) {
	var names []string
	for f := range reflect.TypeFor[ops.Signal]().Fields() {
		names = append(names, f.Name)
	}
	if want := []string{"TaskID", "Action", "Seq", "TaskVersion"}; !slices.Equal(names, want) {
		t.Fatalf("Signal has fields %v; the allow-list is %v", names, want)
	}
	task, v := harness.CountingID(3), int64(4)
	e := domain.Event{
		Seq: 9, ID: harness.CountingID(1), Actor: harness.CountingID(2), Action: "task.update", TaskID: &task,
		TaskVersion: &v, Reason: new("private words"), Changes: []domain.Change{{Field: "title"}},
	}
	s := ops.SignalOf(e)
	if *s.TaskID != task || s.Action != "task.update" || *s.Seq != 9 || *s.TaskVersion != 4 {
		t.Errorf("SignalOf: %+v", s)
	}
	if s := ops.SignalOf(domain.Event{Seq: 1, Action: "setting.set"}); s.TaskID != nil || s.TaskVersion != nil {
		t.Errorf("an event about no task has a null task and version: %+v", s)
	}
}
