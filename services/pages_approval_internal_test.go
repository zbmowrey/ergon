package services

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Whatever an approval covers is on the page that asks for it (02#11.1): a field that a change of would
// clear the approval, and that the owner did not see, would be signed blind.
func TestAnApprovalShowsEveryFieldItCovers(t *testing.T) {
	covered := domain.ApprovedFields()
	for _, name := range []string{"title", "description", "goal", "prohibited", "lane", "parent_id", "review_required"} {
		if !domain.ApprovalCovers([]string{name}) {
			t.Errorf("a change of %s keeps the approval", name)
		}
	}
	if domain.ApprovalCovers([]string{"priority", "tags", "due_at"}) {
		t.Error("a change of the planning fields clears the approval")
	}
	var task domain.Task
	fields := domain.Input{
		"title": "Tidy", "description": "Then push to production", "goal": "g", "owner_words": "do it", "repo": "ergon", "area": "web",
		"project": "p", "source_url": "https://example.test", "source_ref": "x", "external_ref": "y", "lane": "any", "agent_kind": "codex",
		"scope": "s", "allowed_changes": "a", "verification": "v", "prohibited": "p", "data_handling": "d", "known_context": "k",
		"deliverable": "d", "escalation": "e", "risk": "high", "reversible": false, "review_required": true, "requires_approval": true,
	}
	if _, err := domain.SetFields(&task, fields, domain.WriterProducer); err != nil {
		t.Fatal(err)
	}
	brief, ok := ApprovalRow(task)["brief"].(map[string]any)
	if !ok {
		t.Fatal("no brief")
	}
	for _, name := range covered {
		if _, given := fields[name]; given && brief[name] == nil {
			t.Errorf("%s is covered and not shown", name)
		}
	}
	if brief["priority"] != nil || brief["parent_id"] != nil {
		t.Errorf("a planning or empty field is shown: %v", brief)
	}
}
