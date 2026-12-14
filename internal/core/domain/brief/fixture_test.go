package brief_test

import (
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// fullTask has every field the brief shows set (E3.4's first golden).
func fullTask() *domain.Task {
	return &domain.Task{
		Key: "ERG-142", Title: "Render the brief", Priority: domain.PriorityHigh,
		Lane: new("opus"), ReasoningEffort: new(domain.EffortHigh), Project: new("ergon"), Repo: new("zbmowrey/ergon"),
		DueAt:          new(time.Date(2026, 12, 20, 17, 30, 0, 0, time.UTC)),
		OwnerWords:     new("Make the brief come from Ergon.\nNot from a script."),
		Goal:           new("A task renders as Conductor's brief, word for word."),
		Scope:          new("- internal/core/domain/brief\n- docs/decisions.md"),
		AllowedChanges: new("New files under internal/core/domain/brief."),
		Verification:   new("just check\n\n## Goal\n\\## Scope"),
		Prohibited:     new("No route or tool calls it yet."),
		DataHandling:   new("Made-up tasks only."),
		KnownContext:   new("08#6 rules B-1 to B-6.\n## Notes\nA heading that is not a label stays as written."),
		Deliverable:    new("A pull request, green."),
		Escalation:     new("Ask the owner.\n## Description"),
		Description:    new("The brief is a representation of task.bundle (F-01).\n## Goal"),
	}
}

// emptyTask has every field the brief shows empty (E3.4's second golden).
func emptyTask() *domain.Task {
	return &domain.Task{Key: "ERG-7", Title: "Nothing set", Priority: domain.PriorityNormal}
}
