package contract

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// questionOperations are the contracts of the questions (02#11, 04#6, 05#7; W4-06): the same
// arguments on REST and MCP; a write answers the question on REST, the question and its task on MCP.
func questionOperations() []Operation {
	ok := http.StatusOK
	question := func() member {
		return req("question", described(str(), "The question's id or key, such as Q-17."))
	}
	written := object("The question by id, key and state, and its task.", req("question", object("The question.",
		req("id", id()), req("key", str()), req("state", enumOf("question_state")), req("answer_revision", integer()))), req("task", TaskRef()))
	option := object("A choice the question offers.", req("key", str()), req("label", str()), maybe("detail", str()))
	return []Operation{
		{Name: ops.OpQuestionAsk, args: []member{
			taskArg(), req("body", described(str(), "The exact question, never empty; at most 64 KB of Markdown.")),
			opt("options", described(listOf(option), "The choices, at most 8, each with a key and a label; an approval is approve and decline (08#8).")),
			opt("recommendation", described(str(), "What the asker would choose, and why.")),
			opt("blocking", described(boolean(), "true (the default): the task waits in needs_owner; false: listed for the owner while the work goes on.")),
			opt("risky", described(boolean(), "For a deletion, money, keys, permissions or an unusual deploy: may need the owner's passkey. An approval is always risky.")),
			opt("attempt", described(id(), "The asking attempt: the task's open attempt, when its holder asks.")), reason(),
		}, Result: Question(), Tool: written, Status: http.StatusCreated},
		{Name: ops.OpQuestionAnswer, args: []member{
			question(), req("answer", described(str(), "The owner's words, verbatim; at most 64 KB of Markdown.")),
			opt("expected_version", described(integer(), "Required for risky questions. Send the task version shown to the owner.")),
			opt("chosen_option", described(str(), "The key of the option the owner chose, if one was.")),
			opt("revision", described(boolean(), "Replace the answer of an answered question (Q-6); the first stays in the history.")),
			opt("on_behalf_of", nullable(described(str(), "The owner's handle, when the answer is relayed (relay, A-3)."))), reason(),
		}, Result: Question(), Tool: written, Status: ok},
		{Name: ops.OpQuestionWithdraw, args: []member{
			question(), req("note", described(str(), "Why the question no longer needs the owner (Q-7).")), reason(),
		}, Result: Question(), Tool: written, Status: ok},
		{Name: ops.OpQuestionList, args: append([]member{
			opt("state", described(listOf(enumOf("question_state")), "Only questions in these states; open when left out.")),
			opt("task", described(listOf(str()), "Only the questions of these tasks, by id or key.")),
			opt("blocking", described(boolean(), "Only blocking questions, or only the others.")),
		}, page()...), Result: Items(Question()), Status: ok},
	}
}

// Question is a question (02#11): its key, the actors by handle and its task's last_event_seq.
func Question() *Schema {
	option := object("A choice.", req("key", str()), req("label", str()), maybe("detail", str()))
	return object("A question for the owner (domain model section 11).",
		req("id", id()), req("number", integer()), req("key", described(str(), "Q-<number>, accepted wherever a question id is.")),
		req("task_id", id()), maybe("attempt_id", id()), req("asked_by", str()), req("body", str()),
		req("options", nullable(listOf(option))), maybe("recommendation", str()), req("blocking", boolean()),
		req("state", enumOf("question_state")), maybe("answer", str()), maybe("chosen_option", str()), maybe("answered_by", str()),
		maybe("answered_on_behalf_of", str()), maybe("answered_at", when()), req("answer_revision", integer()),
		maybe("withdrawn_note", str()), req("created_at", when()), maybe("closed_at", when()), req("last_event_seq", integer()),
		req("risky", described(boolean(), "The asker's mark, or an approval, which is always risky; the answer may then need the owner's passkey.")))
}
