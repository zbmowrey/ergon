package domain

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Search (02#16.3, 04#7.6, P-04): the tasks whose words hold a phrase, best first, each with the
// field that matched and a snippet. PostgreSQL's full-text search is the engine (01#7.5): it stems
// words and drops stop words. The memory store runs the plainer rule below (whole words, any
// case), so the store contract suite searches with words the two read alike.

// The phrase's length in characters (04#7.6), and the snippet's.
const (
	SearchPhraseMin = 2
	SearchPhraseMax = 200
	SnippetMax      = 200
)

// The places a phrase is looked for, in the order a hit names the first that holds one of its
// words: the work contract is its nine fields (02#4.7) as one text.
const (
	MatchTitle       = "title"
	MatchOwnerWords  = "owner_words"
	MatchDescription = "description"
	MatchContract    = "contract"
	MatchComments    = "comments"
)

// The weights of a field's match, as PostgreSQL's ts_rank weighs A to D, so the two stores rank
// alike: the title A, the owner's words and description B, the contract C, a comment D.
const (
	weightTitle    = 1.0
	weightWords    = 0.4
	weightContract = 0.2
	weightComment  = 0.1
)

// SearchHit is one task a search found: its score (higher is better), the first field holding a
// word of the phrase, and up to SnippetMax characters of that field around it.
type SearchHit struct {
	Task    Task
	Flags   FlagSet
	Score   float64
	Field   string
	Snippet string
}

// ContractText is the work contract's nine fields, in 02#4.7's order, joined by spaces.
func ContractText(t Task) string {
	parts := []*string{t.Goal, t.Scope, t.AllowedChanges, t.Verification, t.Prohibited, t.DataHandling, t.KnownContext, t.Deliverable, t.Escalation}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != nil {
			out = append(out, *p)
		}
	}
	return strings.Join(out, " ")
}

// SearchWords are the phrase's words, lower case: its runs of letters and digits.
func SearchWords(phrase string) []string {
	return strings.FieldsFunc(strings.ToLower(phrase), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// SearchTasks is the memory store's rule: the tasks f keeps whose fields together hold every word
// of the phrase, or one of whose comments does (comments maps a task's id to its bodies, oldest
// first); best first, then in the one order (13.5); at most limit.
func SearchTasks(tasks []Task, comments map[[16]byte][]string, phrase string, f TaskFilter, limit int) []SearchHit {
	words := SearchWords(phrase)
	if len(words) == 0 {
		return []SearchHit{}
	}
	out := []SearchHit{}
	for _, t := range tasks {
		if !f.Matches(t) {
			continue
		}
		if hit, ok := searchTask(t, comments[t.ID], words); ok {
			out = append(out, hit)
		}
	}
	order := TaskSort{Key: SortOrder}
	slices.SortFunc(out, func(a, b SearchHit) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), order.Compare(order.PositionOf(a.Task), order.PositionOf(b.Task)))
	})
	return out[:min(len(out), limit)]
}

func searchTask(t Task, comments []string, words []string) (SearchHit, bool) {
	fields := []struct {
		name, text string
		weight     float64
	}{
		{MatchTitle, t.Title, weightTitle},
		{MatchOwnerWords, deref(t.OwnerWords), weightWords},
		{MatchDescription, deref(t.Description), weightWords},
		{MatchContract, ContractText(t), weightContract},
	}
	hit := SearchHit{Task: t}
	var all []string
	for _, f := range fields {
		held := wordsHeld(f.text, words)
		all = append(all, held...)
		if len(held) > 0 {
			hit.Score += f.weight * float64(len(held))
			if hit.Field == "" {
				hit.Field, hit.Snippet = f.name, Snippet(f.text, held[0])
			}
		}
	}
	whole := len(uniq(all)) == len(uniq(words))
	for _, body := range comments {
		if len(wordsHeld(body, words)) == len(uniq(words)) {
			hit.Score += weightComment * float64(len(uniq(words)))
			if hit.Field == "" {
				hit.Field, hit.Snippet = MatchComments, Snippet(body, words[0])
			}
			whole = true
			break
		}
	}
	return hit, whole
}

// wordsHeld are the words that text holds as whole words, in the phrase's order.
func wordsHeld(text string, words []string) []string {
	have := SearchWords(text)
	var out []string
	for _, w := range uniq(words) {
		if slices.Contains(have, w) {
			out = append(out, w)
		}
	}
	return out
}

func uniq(words []string) []string {
	out := slices.Clone(words)
	slices.Sort(out)
	return slices.Compact(out)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Snippet is up to SnippetMax characters of text, on one line, starting a little before the
// first place it holds word (from the start when it holds none).
func Snippet(text, word string) string {
	text = strings.Join(strings.Fields(text), " ")
	from := max(0, strings.Index(strings.ToLower(text), word)-40)
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	return CutSnippet(text[from:])
}

// CutSnippet puts s on one line and cuts it to SnippetMax characters.
func CutSnippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= SnippetMax {
		return s
	}
	return string([]rune(s)[:SnippetMax])
}
