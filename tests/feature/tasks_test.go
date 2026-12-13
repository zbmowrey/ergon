package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// fileTask files a task through the shell's core, as a REST call would, and returns its id.
func fileTask(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	s := services.From(client.Context())
	task, err := s.Core.CreateTask(client.Context(), ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "a task"}})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	return task.ID.String()
}
