package transport

import "github.com/zbmowrey/ergon/internal/core/ops"

// DecodeTaskReady reads task.ready's argument beside the task: the reason, as REST's body and MCP's
// arguments carry it.
func DecodeTaskReady(task string, body map[string]any) (ops.TaskReady, error) {
	in := ops.TaskReady{Task: task}
	return in, decodeMove(ops.OpTaskReady+" takes reason", body, &in.Reason, nil)
}
