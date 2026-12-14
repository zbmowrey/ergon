package transport_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

func summaryOf(title, note string, bodies ...string) ops.TaskSummary {
	t := domain.Task{ID: uuid.Must(uuid.NewV7()), Key: "ERG-7", Title: title, Type: "feature", Status: domain.StatusInbox, Priority: "normal", Version: 2, LastEventSeq: 5}
	if note != "" {
		t.StatusNote, t.BlockedOn = &note, &note
	}
	s := ops.TaskSummary{Task: t}
	for _, b := range bodies {
		s.Notes = append(s.Notes, domain.Comment{ID: uuid.Must(uuid.NewV7()), Author: domain.OwnerActorID(), Kind: domain.CommentNote, Body: b})
	}
	return s
}

func chars(t *testing.T, m map[string]any) int {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return utf8.RuneCount(b)
}

// TestTheSummaryViewHoldsTheKeyFieldsNotesAndLink: 05#6 TaskSummary as phase 2 holds it.
func TestTheSummaryViewHoldsTheKeyFieldsNotesAndLink(t *testing.T) {
	got := transport.TaskSummaryViewJSON(summaryOf("Fix it", "", "first", strings.Repeat("x", 250)), "https://ergon.example/")
	notes, _ := got["notes"].([]map[string]any)
	if got["key"] != "ERG-7" || got["title"] != "Fix it" || got["status"] != "inbox" || fmt.Sprint(got["priority"]) != "normal" ||
		got["url"] != "https://ergon.example/t/ERG-7" || got["status_note"] != nil || got["truncated"] != true || len(notes) != 2 {
		t.Fatalf("summary: %v", got)
	}
	if notes[0]["body"] != "first" || notes[1]["body"] != strings.Repeat("x", transport.NoteChars)+"…" || notes[0]["author"] != domain.OwnerActorID().String() {
		t.Errorf("notes: %v", notes)
	}
	if _, has := got["description"]; has {
		t.Error("the summary holds description")
	}
	if n := chars(t, got); n > transport.SummaryMax {
		t.Errorf("%d characters", n)
	}
}

// TestTheSummaryViewStaysWithinItsBudget: every text at its limit, escapes and wide characters
// included, still makes a view within 1,500 characters (P-20 criterion 1).
func TestTheSummaryViewStaysWithinItsBudget(t *testing.T) {
	long := strings.Repeat("é\"<", 30000)
	for _, s := range []ops.TaskSummary{
		summaryOf(strings.Repeat("ü", domain.TitleMax), strings.Repeat("\"", 500), long, long, long),
		summaryOf(strings.Repeat("t", domain.TitleMax), strings.Repeat("n", 500)),
		summaryOf("short", "", "a", "b", "c"),
	} {
		got := transport.TaskSummaryViewJSON(s, "https://ergon.example")
		if n := chars(t, got); n > transport.SummaryMax {
			t.Errorf("%d characters: %v", n, got)
		}
	}
}
