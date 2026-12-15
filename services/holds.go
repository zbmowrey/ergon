package services

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// Holds are the open attempts by their task's id (W5-08, 07#3.1 row and 07#3.2 card): who holds
// each task and how its lease reads at the clock. A task has at most one open attempt (CL-13).
type Holds map[uuid.UUID]ops.AttemptView

// ReadHolds reads every open attempt with attempt.list, a page at a time. A read that fails leaves
// the holds it has: rows then show no holder rather than failing the whole view.
func ReadHolds(ctx context.Context, core *ops.Core, caller domain.Caller) Holds {
	out := Holds{}
	in := ops.AttemptList{
		States: []string{string(domain.AttemptClaimed), string(domain.AttemptRunning), string(domain.AttemptWaiting)},
		Limit:  ops.PageMax,
	}
	for {
		page, err := core.ListAttempts(ctx, caller, in)
		if err != nil {
			return out
		}
		for _, v := range page.Attempts {
			out[v.Attempt.TaskID] = v
		}
		if !page.More || len(page.Attempts) == 0 {
			return out
		}
		in.Cursor = page.Attempts[len(page.Attempts)-1].Attempt.ID.String()
	}
}

// Row is a task as the List and the Board show it: TaskRow, plus its flags and attention (W6-07),
// and its holder, lease state and last heartbeat while an attempt is open.
func (h Holds) Row(t domain.Task, flags domain.FlagSet) map[string]any {
	row := transport.WithFlags(TaskRow(t), flags)
	if v, ok := h[t.ID]; ok {
		row["holder"] = v.Holder
		row["lease_state"] = string(v.LeaseState)
		row["last_heartbeat_at"] = v.Attempt.LastHeartbeatAt
	}
	return row
}

// AttemptRow is an attempt as attempt.list shows it (04#7).
func AttemptRow(v ops.AttemptView) map[string]any { return transport.AttemptJSON(v) }

// TaskAttempts are a task's attempts as the task page's Attempts section shows them (07#5 item 7,
// O-05): attempt.list's view of each, newest first, with the contract it was told.
func TaskAttempts(ctx context.Context, core *ops.Core, caller domain.Caller, task string) ([]map[string]any, error) {
	page, err := core.ListAttempts(ctx, caller, ops.AttemptList{Tasks: []string{task}, Order: ops.AttemptOrderClaimed, Limit: ops.PageMax})
	out := make([]map[string]any, 0, len(page.Attempts))
	for _, v := range slices.Backward(page.Attempts) {
		row := transport.AttemptJSON(v)
		row["contract_snapshot"] = nil
		if len(v.Attempt.ContractSnapshot) > 0 {
			row["contract_snapshot"] = json.RawMessage(v.Attempt.ContractSnapshot)
		}
		out = append(out, row)
	}
	return out, err
}
