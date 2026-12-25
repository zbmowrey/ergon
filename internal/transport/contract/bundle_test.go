package contract_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// TestABundleWithQuestionsIsValid: a bundle with an answered question and an open one without
// options, as REST and MCP send it, is valid against its schema, which names every member sent.
func TestABundleWithQuestionsIsValid(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	task, err := domain.NewTask(domain.Filing{ID: uuid.New(), Number: 7, By: uuid.New()},
		domain.Input{"title": "Pick a colour"}, domain.WriterProducer, now)
	if err != nil {
		t.Fatal(err)
	}
	open := domain.Question{ID: uuid.New(), Number: 2, TaskID: task.ID, Body: "Which shade?", State: domain.QuestionOpen, CreatedAt: now}
	answered := open
	answered.ID, answered.Number, answered.State = uuid.New(), 1, domain.QuestionAnswered
	answered.Options = []domain.QuestionOption{{Key: "a", Label: "Blue"}}
	answered.Answer, answered.ChosenOption, answered.AnsweredAt, answered.AnswerRevision = new("Blue"), new("a"), &now, 1
	b := domain.Bundle{Task: task, Questions: []domain.BundleQuestion{
		{Question: open, AskedBy: "agent-1"}, {Question: answered, AskedBy: "agent-1", AnsweredBy: new("owner")},
	}}
	for surface, s := range map[domain.Surface]*contract.Schema{domain.SurfaceAPI: contract.Bundle(), domain.SurfaceMCP: contract.BundleTool()} {
		doc := asJSON(t, transport.BundleBody(ops.BundleRead{Bundle: b, Budget: 65536}, surface))
		if err := resolved(t, s).Validate(doc); err != nil {
			t.Errorf("%s: %v", surface, err)
		}
		if extra := contract.Undeclared(s, doc); len(extra) > 0 {
			t.Errorf("%s: the schema does not name %v", surface, extra)
		}
		if got, _ := doc.(map[string]any)["questions"].([]any); len(got) != 2 {
			t.Errorf("%s: questions = %v", surface, got)
		}
	}
}
