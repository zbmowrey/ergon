package storetest

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

var searchCases = []struct { //nolint:gochecknoglobals // a read-only table of the suite's cases
	name string
	fn   func(t *testing.T, s Subject)
}{
	{"SearchFindsWordsInEveryFieldAndComments", searchFinds},
}

// searchFinds: a phrase in a title, the owner's words, the contract or a comment finds its task,
// the title ranks first, the filters and deleted tasks narrow it, and a miss is an empty list.
// The words are ones PostgreSQL's English stemmer leaves whole, so both stores read them alike.
func searchFinds(t *testing.T, s Subject) {
	ctx := context.Background()
	title := newTask(t, 1, domain.Input{fTitle: "Cobalt pipeline stalls"})
	words := newTask(t, 2, domain.Input{fTitle: "Second", "owner_words": "the cobalt pipeline is slow again"})
	contract := newTask(t, 3, domain.Input{fTitle: "Third", "goal": "Fix the cobalt pipeline"})
	commented := newTask(t, 4, domain.Input{fTitle: "Fourth"})
	other := newTask(t, 5, domain.Input{fTitle: "Cobalt only"})
	gone := newTask(t, 6, domain.Input{fTitle: "Cobalt pipeline, deleted"})
	gone.DeletedAt = &at
	words.Project = new("ergon")
	note := domain.Comment{
		ID: uuid.Must(uuid.NewV7()), TaskID: commented.ID, Author: domain.OwnerActorID(), Kind: domain.CommentNote,
		Body: "Seen in the cobalt pipeline too", CreatedAt: at, Version: 1,
	}
	insertComments(t, s, []domain.Task{title, words, contract, commented, other, gone}, []domain.Comment{note})
	search := func(phrase string, f domain.TaskFilter) []domain.SearchHit {
		t.Helper()
		hits, err := s.Tasks.SearchTasks(ctx, ops.TaskSearchQuery{Phrase: phrase, Filter: f, Limit: 10})
		if err != nil {
			t.Fatalf("SearchTasks(%q): %v", phrase, err)
		}
		return hits
	}
	hits := search("cobalt pipeline", domain.TaskFilter{})
	got := map[int64]string{}
	for _, h := range hits {
		got[h.Task.Number] = h.Field
		if !strings.Contains(strings.ToLower(h.Snippet), "cobalt") || h.Task.Tags == nil {
			t.Errorf("hit %d: snippet %q, tags %v", h.Task.Number, h.Snippet, h.Task.Tags)
		}
	}
	want := map[int64]string{1: domain.MatchTitle, 2: domain.MatchOwnerWords, 3: domain.MatchContract, 4: domain.MatchComments}
	if len(hits) == 0 || hits[0].Task.Number != 1 || !mapsEqual(got, want) {
		t.Errorf("search: got %v (first %v), want %v with 1 first", got, hits, want)
	}
	if hits := search("cobalt pipeline", domain.TaskFilter{Projects: []string{"ergon"}}); len(hits) != 1 || hits[0].Task.Number != 2 {
		t.Errorf("project filter: %+v", hits)
	}
	if hits := search("cobalt", domain.TaskFilter{}); !slices.ContainsFunc(hits, func(h domain.SearchHit) bool { return h.Task.Number == 5 }) {
		t.Errorf("one word: %+v", hits)
	}
	if hits := search("zirconium", domain.TaskFilter{}); hits == nil || len(hits) != 0 {
		t.Errorf("a miss: %#v, want an empty list", hits)
	}
}

func mapsEqual(a, b map[int64]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
