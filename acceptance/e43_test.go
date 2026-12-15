package acceptance_test

import (
	"net/http"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// E4.3 (docs/11-roadmap.md 5.3, TS-10): one whole path over MCP. A Producer files a task that asks
// for review; a Consumer pulls it, reads its bundle, starts, asks a question; the Producer relays the
// owner's answer; the Consumer finishes and the task waits in review. Changes are requested, the
// Consumer claims again, and the second attempt's bundle holds the first attempt's result and the
// question with its answer; the second finish waits in review and is accepted. Producer and Consumer
// are agents of their own (P-14: the owner's and the shared Producer's writes are near their rate).

// e43Step calls one tool that must be accepted and returns its answer.
func e43Step(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	out, code := tool(t, cs, name, args)
	if code != "" {
		t.Fatalf("%s %v: refused %s: %v", name, args, code, out)
	}
	return out
}

// e43Status is the task's status, read over REST as secret.
func e43Status(t *testing.T, secret, id string) string {
	t.Helper()
	code, body := apiAs(t, secret, http.MethodGet, "/tasks/"+id, nil)
	if code != http.StatusOK {
		t.Fatalf("task.get %s: %d %v", id, code, body)
	}
	return str(body["status"])
}

// e43Want fails unless the task is in status after step.
func e43Want(t *testing.T, secret, id, step, status string) {
	t.Helper()
	if got := e43Status(t, secret, id); got != status {
		t.Fatalf("after %s the task is %s, want %s", step, got, status)
	}
}

// e43Claim claims task id in lane as the Consumer and returns the claim's answer and its attempt's
// id; the claim must be its attempt number n. It names the task: a pull of the lane would also take
// other tests' ready tasks of lane any, which every lane's pull serves.
func e43Claim(t *testing.T, cs *sdk.ClientSession, lane, id string, n float64) (map[string]any, string) {
	t.Helper()
	got := e43Step(t, cs, "queue_claim", map[string]any{"lane": lane, "task": id})
	attempt := str(e43At(got, "attempt", "id"))
	if got["claimed"] != true || str(e43At(got, "task", "id")) != id || attempt == "" || num(e43At(got, "attempt", "number")) != n {
		t.Fatalf("pull %v: %v", n, got)
	}
	return got, attempt
}

// e43Earlier is what the second attempt's bundle must hold: the question with its answer and the
// first attempt's result.
type e43Earlier struct{ question, body, answer, summary string }

// holdsIn fails unless bundle holds the answered question and the first attempt's result.
func (w e43Earlier) holdsIn(t *testing.T, where string, bundle map[string]any) {
	t.Helper()
	answered := false
	for _, row := range rowsOf(bundle, "questions") {
		answered = answered || (row["key"] == w.question && row["body"] == w.body && row["answer"] == w.answer)
	}
	if !answered {
		t.Errorf("%s lacks question %s with its answer: %v", where, w.question, bundle["questions"])
	}
	earlier := rowsOf(bundle, "earlier_attempts")
	if len(earlier) != 1 || num(earlier[0]["number"]) != 1 || earlier[0]["outcome"] != "done" || earlier[0]["summary"] != w.summary {
		t.Errorf("%s lacks the first attempt's result: earlier_attempts %v", where, bundle["earlier_attempts"])
	}
}

func TestE43_WholePathOverMCP(t *testing.T) {
	lane := slug("e43")
	if status, body := api(t, http.MethodPut, "/lanes/"+lane, map[string]any{"name": "E4.3"}, ""); status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("lane.save: %d %v", status, body)
	}
	pCaps, cCaps := []string{"read", "produce", "relay"}, []string{"read", "consume"}
	_, pSecret := agent(t, slug("e43-producer"), pCaps, pCaps)
	_, cSecret := agent(t, slug("e43-consumer"), cCaps, cCaps)
	producer, consumer := mcpSessionAs(t, pSecret), mcpSessionAs(t, cSecret)
	if producer == nil || consumer == nil {
		t.Fatal("could not connect to /mcp")
	}

	// The Producer files and readies the task.
	filed := e43Step(t, producer, "task_create", map[string]any{
		"title": unique("E43 whole path"), "goal": "Port the parser.", "lane": lane, "review_required": true,
	})
	task, _ := filed["task"].(map[string]any)
	id := str(task["id"])
	e43Step(t, producer, "task_ready", map[string]any{"task": id})
	e43Want(t, cSecret, id, "task_ready", "ready")

	// The Consumer pulls, reads one bundle, starts and asks.
	_, first := e43Claim(t, consumer, lane, id, 1)
	if b := e43Step(t, consumer, "task_bundle", map[string]any{"task": id}); str(e43At(b, "task", "goal")) != "Port the parser." {
		t.Errorf("the bundle's task: %v", b["task"])
	}
	e43Step(t, consumer, "attempt_start", map[string]any{"attempt": first})
	e43Want(t, cSecret, id, "attempt_start", "in_progress")
	const ask, reply = "Keep the old parser behind a flag?", "No: remove it."
	asked := e43Step(t, consumer, "question_ask", map[string]any{"task": id, "attempt": first, "body": ask})
	q := str(e43At(asked, "question", "key"))
	e43Want(t, cSecret, id, "question_ask", "needs_owner")

	// The Producer relays the owner's answer; the claim goes on.
	e43Step(t, producer, "question_answer", map[string]any{"question": q, "answer": reply, "on_behalf_of": "owner"})
	e43Want(t, cSecret, id, "question_answer", "in_progress")

	// The Consumer finishes; the task waits for review, and changes are requested.
	const summary = "The parser is ported; the old one is gone."
	e43Step(t, consumer, "attempt_finish", map[string]any{"attempt": first, "outcome": "done", "summary": summary})
	e43Want(t, cSecret, id, "the first finish", "in_review")
	e43Step(t, producer, "review_request_changes", map[string]any{"task": id, "note": "Cover nested lists too.", "on_behalf_of": "owner"})
	e43Want(t, cSecret, id, "review_request_changes", "ready")

	// The second attempt's bundle holds the first attempt's result and the question with its answer.
	got, second := e43Claim(t, consumer, lane, id, 2)
	want := e43Earlier{question: q, body: ask, answer: reply, summary: summary}
	want.holdsIn(t, "the claim's bundle", mapOf(got["bundle"]))
	want.holdsIn(t, "task_bundle", e43Step(t, consumer, "task_bundle", map[string]any{"task": id}))

	// The second finish waits in review and is accepted.
	e43Step(t, consumer, "attempt_start", map[string]any{"attempt": second})
	e43Step(t, consumer, "attempt_finish", map[string]any{"attempt": second, "outcome": "done", "summary": "Nested lists too."})
	e43Want(t, cSecret, id, "the second finish", "in_review")
	e43Step(t, producer, "review_accept", map[string]any{"task": id, "note": "Looks right.", "on_behalf_of": "owner"})
	e43Want(t, cSecret, id, "review_accept", "done")
	if code, body := apiAs(t, cSecret, http.MethodGet, "/tasks/"+id, nil); code != http.StatusOK || str(body["result_attempt_id"]) != second || body["resolution"] != "completed" {
		t.Errorf("the accepted task: %d %v", code, body)
	}
}

// e43At is the value at the path of member names in an answer; nil when one is missing.
func e43At(v any, path ...string) any {
	for _, k := range path {
		v = mapOf(v)[k]
	}
	return v
}

func mapOf(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}
