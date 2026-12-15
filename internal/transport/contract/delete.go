package contract

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// deletionOperations are task.delete and task.restore (04#6.1, 02#13.7): REST only (MCP-16).
func deletionOperations() []Operation {
	return []Operation{
		{Name: ops.OpTaskDelete, args: []member{taskArg(), req("reason", described(str(), "Why the task is deleted."))}, Result: Task(), Status: http.StatusOK},
		{Name: ops.OpTaskRestore, args: []member{taskArg(), opt("reason", described(str(), "Why the task is restored."))}, Result: Task(), Status: http.StatusOK},
	}
}
