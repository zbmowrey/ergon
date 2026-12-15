package brief_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/brief"
)

// The bundle brief shows each question with its options, recommendation and answer, or the note it
// was withdrawn with (C-11 criterion 3).
func TestTheBundleBriefShowsTheQuestionsAndAnswers(t *testing.T) {
	answered := domain.Question{
		Number: 7, State: domain.QuestionAnswered, Body: "Which store?", Recommendation: new("a"),
		Options: []domain.QuestionOption{{Key: "a", Label: "Postgres", Detail: new("the cluster runs it")}, {Key: "b", Label: "SQLite"}},
		Answer:  new("Postgres."), ChosenOption: new("a"),
	}
	withdrawn := domain.Question{Number: 8, State: domain.QuestionWithdrawn, Body: "Still?", WithdrawnNote: new("moot")}
	got := brief.RenderBundle(domain.Bundle{Task: *fullTask(), Questions: []domain.BundleQuestion{
		{Question: answered, AskedBy: "agent-0", AnsweredBy: new("owner")}, {Question: withdrawn, AskedBy: "agent-0"},
	}}, fetch)
	for _, want := range []string{
		"### Q-7 · answered · asked by agent-0\nWhich store?", "- a: Postgres (the cluster runs it)", "- b: SQLite",
		"Recommendation: a", "Answer (owner): Postgres.", "Chosen: a", "### Q-8 · withdrawn · asked by agent-0", "Withdrawn: moot",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the brief lacks %q:\n%s", want, got)
		}
	}
}
