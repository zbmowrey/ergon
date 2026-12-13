package domain_test

import (
	"encoding/base64"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func TestCursorContinuesOnlyItsOwnQuery(t *testing.T) {
	s := domain.TaskSort{Key: domain.SortOrder}
	task := listTask(7, domain.StatusReady, domain.PriorityHigh, "aX")
	c := domain.EncodeCursor("q1", s.PositionOf(task))
	p, err := s.ParseCursor(c, "q1")
	if err != nil || p != s.PositionOf(task) {
		t.Fatalf("ParseCursor(EncodeCursor) = %+v, %v; want the task's position", p, err)
	}
	if _, err := s.ParseCursor(c, "q2"); err == nil {
		t.Error("another query took the cursor")
	}
	if _, err := (domain.TaskSort{Key: domain.SortCreatedAt}).ParseCursor(c, "q1"); err == nil {
		t.Error("a sort by time took a position in the one order")
	}
	for _, bad := range []string{"", "!", base64.RawURLEncoding.EncodeToString([]byte(`{"q":"q1","p":{"n":1},"z":1}`))} {
		if _, err := s.ParseCursor(bad, "q1"); err == nil {
			t.Errorf("ParseCursor(%q) took it", bad)
		}
	}
}

// FuzzParseCursor (TS-13): any string is a cursor of the query or refused, never a panic; what is
// taken is a position the sort can hold, and its own cursor round-trips.
func FuzzParseCursor(f *testing.F) {
	sorts := []domain.TaskSort{{Key: domain.SortOrder}, {Key: domain.SortDueAt, Desc: true}, {Key: domain.SortNumber}}
	due := listAt
	task := listTask(3, domain.StatusInbox, domain.PriorityUrgent, "aV")
	task.DueAt = &due
	for _, s := range sorts {
		f.Add(domain.EncodeCursor("q", s.PositionOf(task)))
	}
	f.Add("eyJxIjoicSIsInAiOnsibiI6MX19")
	f.Fuzz(func(t *testing.T, c string) {
		for _, s := range sorts {
			p, err := s.ParseCursor(c, "q")
			if err != nil {
				continue
			}
			if p.Number < 1 {
				t.Fatalf("ParseCursor(%q) took number %d", c, p.Number)
			}
			if again, err := s.ParseCursor(domain.EncodeCursor("q", p), "q"); err != nil || s.Compare(again, p) != 0 {
				t.Fatalf("the cursor of %+v did not round-trip: %+v, %v", p, again, err)
			}
		}
	})
}

func TestStatusGroupsCoverEveryStatusOnce(t *testing.T) {
	var all []domain.Status
	for _, g := range []domain.StatusGroup{domain.GroupBacklog, domain.GroupQueued, domain.GroupActive, domain.GroupWaiting, domain.GroupClosed} {
		s, _ := domain.StatusesOf(g)
		all = append(all, s...)
	}
	open, _ := domain.StatusesOf(domain.GroupOpen)
	closed, _ := domain.StatusesOf(domain.GroupClosed)
	if len(all) != 9 || len(open)+len(closed) != 9 || slices.ContainsFunc(open, func(s domain.Status) bool { return !s.Open() }) {
		t.Errorf("groups hold %v, open %v", all, open)
	}
	if _, ok := domain.StatusesOf("later"); ok {
		t.Error("StatusesOf took a word that names no group")
	}
}
