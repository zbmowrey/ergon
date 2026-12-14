package domain_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// A snippet is one line of at most SnippetMax characters that starts a little before the word,
// never inside a character (W3-06).
func TestSnippetIsOneShortLineAroundTheWord(t *testing.T) {
	long := strings.Repeat("é ", 100) + "cobalt\n\n" + strings.Repeat("ü", 300)
	s := domain.Snippet(long, "cobalt")
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) != domain.SnippetMax || !strings.Contains(s, "cobalt") || strings.Contains(s, "\n") {
		t.Errorf("snippet %q", s)
	}
	if s := domain.Snippet("no such word here", "cobalt"); s != "no such word here" {
		t.Errorf("no word: %q", s)
	}
	if got := domain.SearchWords("Cobalt-pipeline, ERG-12!"); strings.Join(got, " ") != "cobalt pipeline erg 12" {
		t.Errorf("words: %v", got)
	}
	if hits := domain.SearchTasks(nil, nil, "  ", domain.TaskFilter{}, 5); hits == nil || len(hits) != 0 {
		t.Errorf("no words: %#v", hits)
	}
}

// The memory store's rule (W3-06): every word in the task's fields together, or in one comment;
// the title outranks a comment; the filters apply; the first field holding a word is named.
func TestSearchTasksFindsEveryWordInFieldsOrOneComment(t *testing.T) {
	file := func(n int64, in domain.Input) domain.Task {
		t.Helper()
		task, err := domain.NewTask(domain.Filing{ID: uuid.New(), Number: n, By: uuid.New()}, in, domain.WriterProducer, time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		task.Ordinal = domain.OrdinalAfter("")
		return task
	}
	title := file(1, domain.Input{"title": "Cobalt pipeline", "project": "p"})
	split := file(2, domain.Input{"title": "Cobalt", "goal": "a pipeline"})
	noted := file(3, domain.Input{"title": "Third"})
	half := file(4, domain.Input{"title": "Fourth"})
	comments := map[[16]byte][]string{noted.ID: {"cobalt pipeline seen"}, half.ID: {"cobalt", "pipeline"}}
	hits := domain.SearchTasks([]domain.Task{noted, half, split, title}, comments, "Cobalt PIPELINE", domain.TaskFilter{}, 10)
	var got []string
	for _, h := range hits {
		got = append(got, h.Task.Title+":"+h.Field)
	}
	if strings.Join(got, " ") != "Cobalt pipeline:title Cobalt:title Third:comments" {
		t.Errorf("hits %v", got)
	}
	if hits := domain.SearchTasks([]domain.Task{split, title}, nil, "cobalt", domain.TaskFilter{Projects: []string{"p"}}, 10); len(hits) != 1 || hits[0].Task.ID != title.ID {
		t.Errorf("filtered: %+v", hits)
	}
}
