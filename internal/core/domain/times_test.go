package domain_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestSetFieldsRefusesADueTimeBeforeTheNotBeforeTime(t *testing.T) {
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		held   domain.Input
		in     domain.Input
		refuse bool
	}{
		{"due before not_before", nil, domain.Input{"due_at": start.Add(-time.Minute), "not_before": start}, true},
		{"due equal to not_before", nil, domain.Input{"due_at": start, "not_before": start}, false},
		{"due after not_before", nil, domain.Input{"due_at": start.Add(time.Hour), "not_before": start}, false},
		{"only due, earlier than the held not_before", domain.Input{"not_before": start}, domain.Input{"due_at": start.Add(-time.Hour)}, true},
		{"only not_before, later than the held due", domain.Input{"due_at": start}, domain.Input{"not_before": start.Add(time.Hour)}, true},
		{"clearing not_before", domain.Input{"due_at": start, "not_before": start}, domain.Input{"not_before": nil}, false},
		{"either time alone", nil, domain.Input{"due_at": start}, false},
		{"zones differ, the instants are in order", nil, domain.Input{"due_at": time.Date(2026, 12, 20, 5, 0, 0, 0, time.FixedZone("-05", -5*3600)), "not_before": start}, false},
	}
	for _, c := range cases {
		task := domain.Task{Title: "t", Version: 1}
		if _, err := domain.SetFields(&task, c.held, domain.WriterProducer); err != nil {
			t.Fatalf("%s: holding %v: %v", c.name, c.held, err)
		}
		held := task
		_, err := domain.SetFields(&task, c.in, domain.WriterProducer)
		if !c.refuse {
			if err != nil {
				t.Errorf("%s: refused: %v", c.name, err)
			}
			continue
		}
		ref, ok := domain.RefusalOf(err)
		if !ok || ref.Code != domain.CodeValidationFailed || len(ref.Fields) != 1 ||
			ref.Fields[0].Field != "due_at" || ref.Fields[0].Code != domain.FieldOutOfRange {
			t.Errorf("%s: %v, want validation_failed naming due_at out_of_range", c.name, err)
		}
		if !sameTime(task.DueAt, held.DueAt) || !sameTime(task.NotBefore, held.NotBefore) {
			t.Errorf("%s: the refused write changed the task", c.name)
		}
	}
}

func TestSetFieldsDoesNotJudgeTimesAWriteLeavesAlone(t *testing.T) {
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	early := start.Add(-time.Hour)
	task := domain.Task{Title: "t", DueAt: &early, NotBefore: &start}
	if _, err := domain.SetFields(&task, domain.Input{"title": "u"}, domain.WriterProducer); err != nil {
		t.Errorf("a write of the title only was refused for the held times: %v", err)
	}
}

func TestTimesAreStoredInUTC(t *testing.T) {
	task := domain.Task{Title: "t"}
	at := time.Date(2026, 12, 20, 17, 0, 0, 0, time.FixedZone("+09", 9*3600))
	if _, err := domain.SetFields(&task, domain.Input{"due_at": at, "not_before": at}, domain.WriterProducer); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]*time.Time{"due_at": task.DueAt, "not_before": task.NotBefore} {
		if got == nil || got.Location() != time.UTC || !got.Equal(at) {
			t.Errorf("%s: %v, want %v in UTC", name, got, at.UTC())
		}
	}
}

func sameTime(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}
