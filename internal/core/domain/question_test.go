package domain_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

func fieldCodes(err error) []string {
	r, ok := domain.RefusalOf(err)
	if !ok {
		return nil
	}
	out := []string{}
	for _, f := range r.Fields {
		out = append(out, f.Field+":"+string(f.Code))
	}
	return out
}

// A question's words and options are checked before it is asked (02#11, W4-06b).
func TestAQuestionsWordsAndOptionsAreChecked(t *testing.T) {
	opt := func(key, label string) domain.QuestionOption { return domain.QuestionOption{Key: key, Label: label} }
	many := []domain.QuestionOption{}
	for i := range domain.OptionsMax + 1 {
		many = append(many, opt(string(rune('a'+i)), "x"))
	}
	for name, c := range map[string]struct {
		in   domain.QuestionInput
		want string
	}{
		"not UTF-8":      {domain.QuestionInput{Body: new("\xff")}, "body:malformed"},
		"too many":       {domain.QuestionInput{Body: new("q"), Options: many}, "options:too_long"},
		"no label":       {domain.QuestionInput{Body: new("q"), Options: []domain.QuestionOption{opt("a", " ")}}, "options:malformed"},
		"a long detail":  {domain.QuestionInput{Body: new("q"), Options: []domain.QuestionOption{{Key: "a", Label: "A", Detail: new(strings.Repeat("x", domain.MarkdownMax+1))}}}, "options:too_long"},
		"two keys alike": {domain.QuestionInput{Body: new("q"), Options: []domain.QuestionOption{opt("a", "A"), opt("a", "B")}}, "options:not_allowed"},
	} {
		if got := fieldCodes(domain.CheckQuestion(c.in)); !slices.Contains(got, c.want) {
			t.Errorf("%s: %v; want %s", name, got, c.want)
		}
	}
	if got := fieldCodes(domain.CheckAnswer(new("yes"), new(" "))); !slices.Contains(got, "chosen_option:malformed") {
		t.Errorf("a blank chosen option: %v", got)
	}
}

// Question keys read back to their numbers; anything else is no key (RF-09).
func TestQuestionKeysReadBack(t *testing.T) {
	for in, want := range map[string]int64{"Q-17": 17, "q-3": 3, "ERG-3": 0, "Q-0": 0, "Q-x": 0} {
		if n, ok := domain.QuestionNumber(in); ok != (want > 0) || (ok && n != want) {
			t.Errorf("%q: %d %v", in, n, ok)
		}
	}
}

// A task's questions are shown open first, then by number (04#8).
func TestQuestionsSortOpenFirst(t *testing.T) {
	qs := []domain.Question{
		{Number: 1, State: domain.QuestionAnswered},
		{Number: 3, State: domain.QuestionOpen},
		{Number: 2, State: domain.QuestionOpen},
		{Number: 4, State: domain.QuestionWithdrawn},
	}
	slices.SortStableFunc(qs, domain.QuestionSort)
	got := []int64{}
	for _, q := range qs {
		got = append(got, q.Number)
	}
	if !slices.Equal(got, []int64{2, 3, 1, 4}) {
		t.Errorf("sorted: %v", got)
	}
}
