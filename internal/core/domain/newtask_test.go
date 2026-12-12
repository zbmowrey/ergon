package domain_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func filing(number int64) domain.Filing {
	return domain.Filing{ID: uuid.Must(uuid.NewV7()), Number: number, By: uuid.Must(uuid.NewV7())}
}

var filedAt = time.Date(2026, 12, 12, 9, 30, 0, 123456789, time.UTC)

func TestNewTaskFilesIntoInboxWithEveryRequiredFieldSet(t *testing.T) {
	id, by := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	task, err := domain.NewTask(domain.Filing{ID: id, Number: 7, By: by}, domain.Input{"title": "Write the store"}, domain.WriterProducer, filedAt)
	if err != nil {
		t.Fatal(err)
	}
	task.Ordinal = domain.OrdinalAfter("")
	checkFiled(t, task, id, by)
	task.Key = domain.TaskKey(domain.DefaultKeyPrefix, task.Number)
	task.LastEventSeq = 1
	for _, f := range domain.TaskFields() {
		if f.Null == domain.NullNever {
			if p := f.Check(f.Get(&task)); p != nil {
				t.Errorf("required field %s: %s", f.Name, p.Problem)
			}
		}
	}
}

func checkFiled(t *testing.T, task domain.Task, id, by uuid.UUID) {
	t.Helper()
	at := domain.StorageTime(filedAt)
	switch {
	case task.ID != id || task.Number != 7 || task.CreatedBy != by:
		t.Errorf("identity: %v %d %v", task.ID, task.Number, task.CreatedBy)
	case task.Status != domain.StatusInbox || task.StatusReason != nil || task.Version != 1:
		t.Errorf("status %q reason %v version %d, want inbox, none, 1", task.Status, task.StatusReason, task.Version)
	case task.Type != domain.TypeTask || task.Priority != domain.PriorityNormal || string(task.Custom) != "{}":
		t.Errorf("defaults: type %q priority %q custom %s", task.Type, task.Priority, task.Custom)
	}
	for name, when := range map[string]time.Time{
		"created_at": task.CreatedAt, "updated_at": task.UpdatedAt, "last_activity_at": task.LastActivityAt,
		"status_changed_at": task.StatusChangedAt,
	} {
		if !when.Equal(at) {
			t.Errorf("%s is %v, want %v", name, when, at)
		}
	}
	if task.ReadyAt != nil || task.ClosedAt != nil {
		t.Error("a new task has no ready or closed time")
	}
}

func TestNewTaskTakesTheInputOverTheDefaults(t *testing.T) {
	in := domain.Input{
		"title": "Urgent", "priority": "urgent", "type": "bug", "tags": []string{"B", "a", "b"},
		"custom": json.RawMessage(`{"k":1}`), "requires_approval": true,
	}
	task, err := domain.NewTask(filing(1), in, domain.WriterProducer, filedAt)
	if err != nil {
		t.Fatal(err)
	}
	if task.Priority != domain.PriorityUrgent || task.Type != domain.TypeBug || !task.RequiresApproval ||
		len(task.Tags) != 2 || task.Tags[0] != "a" || string(task.Custom) != `{"k":1}` {
		t.Errorf("input not taken: %+v", task)
	}
}

func TestNewTaskRefusesBadInputAndErgonsFields(t *testing.T) {
	cases := map[string]struct {
		in   domain.Input
		code domain.Code
	}{
		"no title":      {domain.Input{}, domain.CodeValidationFailed},
		"blank title":   {domain.Input{"title": " "}, domain.CodeValidationFailed},
		"status is S":   {domain.Input{"title": "x", "status": "ready"}, domain.CodeFieldNotWritable},
		"unknown field": {domain.Input{"title": "x", "colour": "red"}, domain.CodeValidationFailed},
		"bad enum":      {domain.Input{"title": "x", "priority": "soon"}, domain.CodeValidationFailed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := domain.NewTask(filing(1), c.in, domain.WriterProducer, filedAt)
			if r, ok := domain.RefusalOf(err); !ok || r.Code != c.code {
				t.Fatalf("want %s, got %v", c.code, err)
			}
		})
	}
}
