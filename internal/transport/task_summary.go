package transport

import (
	"encoding/json"
	"unicode/utf8"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// SummaryMax is the summary view's budget, in characters of its JSON on REST, nulls included
// (05#6 TaskSummary, P-20 criterion 1: under 1,500); MCP leaves the nulls out, so it is shorter.
// NoteChars is how much of a note's body the view keeps (05#6: the first 200 characters).
const (
	SummaryMax = 1500
	NoteChars  = 200
	keepChars  = 20
	ellipsis   = "…"
)

// TaskSummaryViewJSON is task.get's summary view (P-20): the task's key fields, notes (its last
// comments, oldest first: kind, author, created_at and the first NoteChars of body) and url, the
// link to its detail pane. A text cut ends with "…" and sets truncated. Over SummaryMax, the
// notes' bodies are cut first, oldest first, then status_note, blocked_on and title.
func TaskSummaryViewJSON(s ops.TaskSummary, appURL string) map[string]any {
	task := TaskJSON(s.Task)
	out := make(map[string]any, len(domain.SummaryViewFields())+3)
	for _, name := range domain.SummaryViewFields() {
		out[name] = task[name]
		if p, ok := task[name].(*string); ok {
			out[name] = orNil(p)
		}
	}
	notes := make([]map[string]any, 0, len(s.Notes))
	cut := false
	for _, n := range s.Notes {
		note := map[string]any{fieldKind: n.Kind, fieldAuthor: n.Author.String(), fieldCreatedAt: wire(n.CreatedAt), fieldBody: n.Body}
		cut = cutText(note, fieldBody, NoteChars) || cut
		notes = append(notes, note)
	}
	WithFlags(out, s.Flags)
	out["notes"], out["url"], out["truncated"] = notes, TaskURL(appURL, s.Task.Key), cut
	slots := make([]slot, 0, len(notes)+3)
	for _, note := range notes {
		slots = append(slots, slot{note, fieldBody})
	}
	fit(out, append(slots, slot{out, "status_note"}, slot{out, "blocked_on"}, slot{out, "title"}))
	return out
}

// slot is a text the summary view may cut: a member of the view or of one of its notes.
type slot struct {
	in   map[string]any
	name string
}

// fit cuts the slots' texts, in order, until out is within SummaryMax characters.
func fit(out map[string]any, slots []slot) {
	for _, s := range slots {
		over := size(out) - SummaryMax
		if over <= 0 {
			return
		}
		if text, ok := s.in[s.name].(string); ok && cutText(s.in, s.name, max(utf8.RuneCountInString(text)-over-1, keepChars)) {
			out["truncated"] = true
		}
	}
}

// cutText cuts m[name] to n characters and "…" when it is longer, and reports whether it did.
func cutText(m map[string]any, name string, n int) bool {
	text, ok := m[name].(string)
	if !ok || utf8.RuneCountInString(text) <= n {
		return false
	}
	m[name] = string([]rune(text)[:n]) + ellipsis
	return true
}

// size is m's length in characters of JSON.
func size(m map[string]any) int {
	b, err := json.Marshal(m)
	if err != nil {
		return 0
	}
	return utf8.RuneCount(b)
}
