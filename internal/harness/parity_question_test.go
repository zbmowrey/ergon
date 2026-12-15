package harness_test

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// questionRows are the questions' rows (W4-06): a blocking question on ERG-3 (inbox, so it moves to
// needs_owner), answered and withdrawn as Q-1 after it is asked; a blank body, a blank answer, a
// withdrawal with no note and an unknown state are refused.
func questionRows() map[string]row {
	post := func(path, body string, args map[string]any, key string) call {
		return call{method: http.MethodPost, path: path, body: body, args: args, key: key}
	}
	ask := func(key string) *call {
		c := post("/tasks/ERG-3/questions", `{"body":"Which way?","options":[{"key":"a","label":"A"},{"key":"b","label":"B"}],"recommendation":"a"}`,
			map[string]any{"task": "ERG-3", "body": "Which way?", "options": []any{map[string]any{"key": "a", "label": "A"}, map[string]any{"key": "b", "label": "B"}}, "recommendation": "a"}, key)
		c.op = ops.OpQuestionAsk
		return &c
	}
	return map[string]row{
		ops.OpQuestionAsk: {
			accepted: *ask("parity-ask-1"),
			refused:  new(post("/tasks/ERG-3/questions", `{"body":" "}`, map[string]any{"task": "ERG-3", "body": " "}, "parity-ask-2")),
		},
		ops.OpQuestionAnswer: {
			before:   ask("parity-answer-0"),
			accepted: post("/questions/Q-1/answer", `{"answer":"B, please","chosen_option":"b","reason":"TS-6"}`, map[string]any{"question": "Q-1", "answer": "B, please", "chosen_option": "b", "reason": "TS-6"}, "parity-answer-1"),
			refused:  new(post("/questions/Q-1/answer", `{"answer":" "}`, map[string]any{"question": "Q-1", "answer": " "}, "parity-answer-2")),
		},
		ops.OpQuestionWithdraw: {
			before:   ask("parity-withdraw-0"),
			accepted: post("/questions/Q-1/withdraw", `{"note":"moot"}`, map[string]any{"question": "Q-1", "note": "moot"}, "parity-withdraw-1"),
			refused:  new(post("/questions/Q-1/withdraw", `{}`, map[string]any{"question": "Q-1"}, "parity-withdraw-2")),
		},
		ops.OpQuestionList: {
			accepted: call{method: http.MethodGet, path: "/questions?state=open&limit=1", args: map[string]any{"state": []any{"open"}, "limit": 1}},
			refused:  &call{method: http.MethodGet, path: "/questions?state=nope", args: map[string]any{"state": []any{"nope"}}},
		},
	}
}
