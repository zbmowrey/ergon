package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// queueRows are the queue's and an attempt's rows (W4-01): ERG-4 is claimed by name; the seeded
// attempt on ERG-5 ({held}) is started, kept and released. A claim names neither lane nor task, a
// peek asks for too many, an attempt id is no id, a progress note is empty and a release gives
// no reason, and a finish gives no summary.
func queueRows() map[string]row {
	post := func(path, body string, args map[string]any, key string) call {
		return call{method: http.MethodPost, path: path, body: body, args: args, key: key}
	}
	get := func(path string, args map[string]any) call {
		return call{method: http.MethodGet, path: path, args: args}
	}
	return map[string]row{
		ops.OpReviewAccept: {
			accepted: post("/tasks/ERG-6/review/accept", `{"note":"TS-6"}`, map[string]any{"task": "ERG-6", "note": "TS-6"}, "parity-accept-1"),
			refused:  new(post("/tasks/ERG-1/review/accept", `{}`, map[string]any{"task": "ERG-1"}, "parity-accept-2")),
		},
		ops.OpReviewRequestChanges: {
			accepted: post("/tasks/ERG-7/review/request_changes", `{"note":"TS-6"}`, map[string]any{"task": "ERG-7", "note": "TS-6"}, "parity-changes-1"),
			refused:  new(post("/tasks/ERG-7/review/request_changes", `{}`, map[string]any{"task": "ERG-7"}, "parity-changes-2")),
		},
		ops.OpQueueClaim: {
			accepted: post("/queue/claim", `{"task":"ERG-4","worker_label":"TS-6","reason":"TS-6"}`, map[string]any{"task": "ERG-4", "worker_label": "TS-6", "reason": "TS-6"}, "parity-claim-1"),
			refused:  new(post("/queue/claim", `{"model":"TS-6"}`, map[string]any{"model": "TS-6"}, "parity-claim-2")),
		},
		ops.OpQueuePeek: {
			accepted: get("/queue/peek?lane=any&limit=1", map[string]any{"lane": "any", "limit": 1}),
			refused:  new(get("/queue/peek?limit=21", map[string]any{"limit": 21})),
		},
		ops.OpAttemptStart: {
			accepted: post("/attempts/{held}/start", `{"session_ref":"TS-6","reason":"TS-6"}`, map[string]any{"attempt": "{held}", "session_ref": "TS-6", "reason": "TS-6"}, "parity-start-1"),
			refused:  new(post("/attempts/ERG-5/start", `{}`, map[string]any{"attempt": "ERG-5"}, "parity-start-2")),
		},
		ops.OpAttemptHeartbeat: {
			accepted: post("/attempts/{held}/heartbeat", `{"progress_note":"TS-6"}`, map[string]any{"attempt": "{held}", "progress_note": "TS-6"}, "parity-heartbeat-1"),
			refused:  new(post("/attempts/{held}/heartbeat", `{"progress_note":""}`, map[string]any{"attempt": "{held}", "progress_note": ""}, "parity-heartbeat-2")),
		},
		ops.OpAttemptFinish: {
			accepted: post("/attempts/{held}/finish", `{"outcome":"partial","summary":"TS-6","changed":[],"commits":[{"sha":"abc1234"}],"findings":["TS-6"],"blocked_on":"TS-6","reason":"TS-6"}`,
				map[string]any{"attempt": "{held}", "outcome": "partial", "summary": "TS-6", "changed": []any{}, "commits": []any{map[string]any{"sha": "abc1234"}}, "findings": []any{"TS-6"}, "blocked_on": "TS-6", "reason": "TS-6"}, "parity-finish-1"),
			refused: new(post("/attempts/{held}/finish", `{"outcome":"done"}`, map[string]any{"attempt": "{held}", "outcome": "done"}, "parity-finish-2")),
		},
		ops.OpAttemptGet: {
			accepted: get("/attempts/{held}", map[string]any{"attempt": "{held}"}),
			refused:  new(get("/attempts/ERG-5", map[string]any{"attempt": "ERG-5"})),
		},
		ops.OpAttemptList: {
			accepted: get("/attempts?lane=any&state=claimed&lease_state=live&limit=1", map[string]any{"lane": []string{"any"}, "state": []string{"claimed"}, "lease_state": []string{"live"}, "limit": 1}),
			refused:  new(get("/attempts?state=bad", map[string]any{"state": []string{"bad"}})),
		},
		ops.OpAttemptNudge: {
			accepted: post("/attempts/{held}/nudge", `{"kind":"probe","note":"TS-6"}`, map[string]any{"attempt": "{held}", "kind": "probe", "note": "TS-6"}, "parity-nudge-1"),
			refused:  new(post("/attempts/{held}/nudge", `{"kind":"shout"}`, map[string]any{"attempt": "{held}", "kind": "shout"}, "parity-nudge-2")),
		},
		ops.OpAttemptRecordUsage: {
			accepted: post("/attempts/{held}/record_usage", `{"input_tokens":120,"cost_usd":"0.4120","reason":"TS-6"}`, map[string]any{"attempt": "{held}", "input_tokens": 120, "cost_usd": "0.4120", "reason": "TS-6"}, "parity-usage-1"),
			refused:  new(post("/attempts/{held}/record_usage", `{"input_tokens":-1}`, map[string]any{"attempt": "{held}", "input_tokens": -1}, "parity-usage-2")),
		},
		ops.OpActorHold: {
			accepted: post("/actors/agent-0/hold", `{"reason":"TS-6"}`, map[string]any{"actor": "agent-0", "reason": "TS-6"}, "parity-hold-1"),
			refused:  new(post("/actors/agent-0/hold", `{}`, map[string]any{"actor": "agent-0"}, "parity-hold-2")),
		},
		ops.OpActorUnhold: {
			before:   &call{op: ops.OpActorHold, method: http.MethodPost, path: "/actors/agent-0/hold", body: `{"reason":"TS-6 before"}`, args: map[string]any{"actor": "agent-0", "reason": "TS-6 before"}, key: "parity-unhold-0"},
			accepted: post("/actors/agent-0/unhold", `{"reason":"TS-6"}`, map[string]any{"actor": "agent-0", "reason": "TS-6"}, "parity-unhold-1"),
			refused:  new(post("/actors/nobody/unhold", `{}`, map[string]any{"actor": "nobody"}, "parity-unhold-2")),
		},
		ops.OpAttemptRelease: {
			accepted: post("/attempts/{held}/release", `{"reason":"TS-6"}`, map[string]any{"attempt": "{held}", "reason": "TS-6"}, "parity-release-1"),
			refused:  new(post("/attempts/{held}/release", `{}`, map[string]any{"attempt": "{held}"}, "parity-release-2")),
		},
	}
}
