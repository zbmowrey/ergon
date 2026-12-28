package mcp_test

import (
	"context"
	"errors"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// made files a task with more fields than its title and readies it; it answers the key.
func made(t *testing.T, cs *sdk.ClientSession, title string, more map[string]any) string {
	t.Helper()
	args := map[string]any{"title": title, "goal": "A made-up goal", "lane": "any"}
	maps.Copy(args, more)
	task, _ := ts5Call(t, cs, "task.create", args)["task"].(map[string]any)
	key, _ := task["key"].(string)
	ts5Call(t, cs, "task.ready", map[string]any{"task": key})
	return key
}

// finished claims the task and ends the attempt with the outcome and the summary.
func finished(t *testing.T, cs *sdk.ClientSession, key, outcome, summary string) {
	t.Helper()
	attempt, _ := ts5Call(t, cs, "queue.claim", map[string]any{"task": key})["attempt"].(map[string]any)
	ts5Call(t, cs, "attempt.finish", map[string]any{"attempt": attempt["id"], "outcome": outcome, "summary": summary})
}

func holdsAll(t *testing.T, what, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, text)
		}
	}
}

// TestOwnerQueueListsWhatWaitsForTheOwner: the open questions with their options and
// recommendation, the approvals and the reviews, each under its own heading, and the rule that an
// answer is recorded only in the owner's own words (05#12).
func TestOwnerQueueListsWhatWaitsForTheOwner(t *testing.T) {
	cs := ownerSession(t)
	empty, err := promptText(t, cs, "owner_queue", nil)
	if err != nil || strings.Count(empty, "None.\n") != 3 {
		t.Errorf("an empty queue: %v %q", err, empty)
	}
	asked := made(t, cs, "Asked", nil)
	ts5Call(t, cs, "question.ask", map[string]any{
		"task": asked, "body": "Which colour?", "recommendation": "Blue, it is calm",
		"options": []any{map[string]any{"key": "a", "label": "Blue", "detail": "like the sea"}, map[string]any{"key": "b", "label": "Red"}},
	})
	made(t, cs, "To approve", map[string]any{"requires_approval": true})
	finished(t, cs, made(t, cs, "To review", map[string]any{"review_required": true}), "done", "It is\nblue now")
	made(t, cs, "Only ready", nil)

	text, err := promptText(t, cs, "owner_queue", nil)
	if err != nil {
		t.Fatal(err)
	}
	holdsAll(t, "owner_queue", text, "only in the owner's own words, verbatim", "question_answer", "task_decide_approval", "review_accept", "get that answered first", "at most 500 characters", "comment_add",
		`on_behalf_of to "owner"`, "### Q-1 · ERG-1 · Asked\n\nWhich colour?", "- option a: Blue (like the sea)\n- option b: Red\n", "- recommendation: Blue, it is calm")
	_, waits, _ := strings.Cut(text, "## Waiting for approval")
	approvals, reviews, _ := strings.Cut(waits, "## Waiting for review")
	if !strings.Contains(approvals, "- ERG-2 · To approve · goal: A made-up goal · version: 2\n") || strings.Contains(approvals, "ERG-1 ") || strings.Contains(approvals, "ERG-3") {
		t.Errorf("approvals: %q", approvals)
	}
	if !strings.Contains(reviews, "- ERG-3 · To review · last attempt: done, It is blue now\n") || strings.Contains(text, "Only ready") {
		t.Errorf("reviews: %q", reviews)
	}
}

// TestOwnerQueueStaysWithinItsCap: questions at the size limit are cut with a mark, the ones left
// out are said to be, and the work that waits for review still shows (05#12: 32 KB).
func TestOwnerQueueStaysWithinItsCap(t *testing.T) {
	cs := ownerSession(t)
	finished(t, cs, made(t, cs, "To review", map[string]any{"review_required": true}), "done", strings.Repeat("ü", 5000))
	asked := made(t, cs, "Asked", nil)
	for range 6 {
		ts5Call(t, cs, "question.ask", map[string]any{"task": asked, "body": strings.Repeat("ü", domain.MarkdownMax/2), "blocking": false})
	}
	text, err := promptText(t, cs, "owner_queue", nil)
	if err != nil || len(text) > 32<<10 {
		t.Fatalf("%v, %d bytes", err, len(text))
	}
	holdsAll(t, "owner_queue", text, "ü[…]\n\nThis question is cut", "question_list of task ERG-2", "More are open than shown", "- ERG-1 · To review · last attempt: done, ü")
}

// TestOwnerQueueSaysWhenMoreTasksWait: approvals and reviews past their share of the cap, and
// tasks past the page read, are each said to be left out.
func TestOwnerQueueSaysWhenMoreTasksWait(t *testing.T) {
	const approvals, reviews = "More may wait than shown: task_list with status needs_owner", "More may wait than shown: task_list with status in_review"
	long := ownerSession(t)
	for range 40 {
		made(t, long, "To approve", map[string]any{"requires_approval": true, "goal": strings.Repeat("g", 900)})
	}
	for range 12 {
		finished(t, long, made(t, long, "To review", map[string]any{"review_required": true}), "done", strings.Repeat("s", 900))
	}
	text, err := promptText(t, long, "owner_queue", nil)
	if err != nil || len(text) > 32<<10 {
		t.Fatalf("%v, %d bytes", err, len(text))
	}
	holdsAll(t, "owner_queue", text, approvals, reviews, "- ERG-1 · To approve", "- ERG-41 · To review")

	many := ownerSession(t)
	for range 101 {
		made(t, many, "To approve", map[string]any{"requires_approval": true})
	}
	if text, err = promptText(t, many, "owner_queue", nil); err != nil {
		t.Fatal(err)
	}
	holdsAll(t, "owner_queue past a page", text, approvals, reviews)
}

// TestTriageStaysWithinItsCap: rows at their size limit that do not fit are said to be left out.
func TestTriageStaysWithinItsCap(t *testing.T) {
	cs := ownerSession(t)
	for range 20 {
		key := made(t, cs, strings.Repeat("ü", domain.TitleMax), nil)
		finished(t, cs, key, "blocked", strings.Repeat("ü", 900))
		ts5Call(t, cs, "task.unblock", map[string]any{"task": key})
		ts5Call(t, cs, "task.block", map[string]any{"task": key, "reason": "Waits", "blocked_on": strings.Repeat("ü", domain.LineMax)})
	}
	text, err := promptText(t, cs, "triage", nil)
	if err != nil || len(text) > 32<<10 {
		t.Fatalf("%v, %d bytes", err, len(text))
	}
	holdsAll(t, "triage", text, "- ERG-1 · ü", "More are blocked than shown")
}

// The stores that fail one read each once armed.
type (
	badTasks struct {
		ops.TaskStore
		armed *atomic.Bool
	}
	badAttempts struct {
		ops.AttemptStore
		armed *atomic.Bool
	}
	badQuestions struct {
		ops.QuestionStore
		armed *atomic.Bool
	}
)

var errStore = errors.New("the store is away")

func (b badTasks) ListTasks(ctx context.Context, q ops.TaskListQuery) ([]domain.Task, error) {
	if b.armed.Load() {
		return nil, errStore
	}
	return b.TaskStore.ListTasks(ctx, q)
}

func (b badAttempts) ListAttempts(ctx context.Context, q ops.AttemptQuery) ([]domain.Attempt, error) {
	if b.armed.Load() {
		return nil, errStore
	}
	return b.AttemptStore.ListAttempts(ctx, q)
}

func (b badQuestions) ListQuestions(ctx context.Context, q ops.QuestionQuery) ([]domain.Question, error) {
	if b.armed.Load() {
		return nil, errStore
	}
	return b.QuestionStore.ListQuestions(ctx, q)
}

// TestAFailedReadFailsThePrompt: a list that could not be read is an error, never "None" or an
// empty resource.
func TestAFailedReadFailsThePrompt(t *testing.T) {
	var tasks, attempts, questions atomic.Bool
	h := harness.NewCore(t, func(p *ops.Ports) {
		p.Tasks, p.Attempts, p.Questions = badTasks{p.Tasks, &tasks}, badAttempts{p.Attempts, &attempts}, badQuestions{p.Questions, &questions}
	})
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	cs := session(t, srv.URL, harness.Token(t, h, domain.OwnerHandle, nil, domain.AllCapabilities()))
	made(t, cs, "To approve", map[string]any{"requires_approval": true})
	ts5Call(t, cs, "task.block", map[string]any{"task": made(t, cs, "Stuck", nil), "reason": "Waits"})
	for _, row := range []struct {
		prompt string
		fails  *atomic.Bool
	}{{"owner_queue", &tasks}, {"owner_queue", &attempts}, {"owner_queue", &questions}, {"triage", &tasks}, {"triage", &attempts}} {
		if _, err := promptText(t, cs, row.prompt, nil); err != nil {
			t.Fatal(err)
		}
		row.fails.Store(true)
		if text, err := promptText(t, cs, row.prompt, nil); err == nil {
			t.Errorf("%s without a store: %q", row.prompt, text)
		}
		row.fails.Store(false)
	}
	questions.Store(true)
	if _, err := readJSON(t, cs, "ergon://questions/open"); err == nil {
		t.Error("the open questions without a store: no error")
	}
}

// TestTriageTellsHowTheLastAttemptEnded: the newest attempt's outcome and summary, or the note of
// one that was never finished, on the task's one line.
func TestTriageTellsHowTheLastAttemptEnded(t *testing.T) {
	cs := ownerSession(t)
	key := made(t, cs, "Tried twice", nil)
	attempt, _ := ts5Call(t, cs, "queue.claim", map[string]any{"task": key})["attempt"].(map[string]any)
	ts5Call(t, cs, "attempt.release", map[string]any{"attempt": attempt["id"], "reason": "The first one let go"})
	block := func(key string) { ts5Call(t, cs, "task.block", map[string]any{"task": key, "reason": "Waits"}) }
	block(key)
	untried := made(t, cs, "Untried", nil)
	block(untried)
	text, err := promptText(t, cs, "triage", nil)
	if err != nil {
		t.Fatal(err)
	}
	holdsAll(t, "triage", text, "- ERG-1 · Tried twice", "last attempt: released, The first one let go\n", "- ERG-2 · Untried", "last attempt: none\n")
	ts5Call(t, cs, "task.unblock", map[string]any{"task": key})
	finished(t, cs, key, "blocked", "The key is missing")
	if text, err = promptText(t, cs, "triage", nil); err != nil {
		t.Fatal(err)
	}
	holdsAll(t, "triage", text, "last attempt: blocked, The key is missing\n")
}

// TestWorkTaskNamesTheClaim: work_task claims the task or the lane it is given, and refuses
// neither, both, and a name that would pass the cap.
func TestWorkTaskNamesTheClaim(t *testing.T) {
	cs := ownerSession(t)
	for want, args := range map[string]map[string]string{
		`queue_claim with task "ERG-1"`: {"task": " ERG-1 "},
		`queue_claim with lane "any"`:   {"lane": "any"},
	} {
		text, err := promptText(t, cs, "work_task", args)
		if err != nil {
			t.Fatal(err)
		}
		holdsAll(t, "work_task", text, want, "attempt_heartbeat at the interval the claim gives", "attempt_finish", "question_ask")
	}
	for _, args := range []map[string]string{{}, {"task": "ERG-1", "lane": "any"}, {"lane": strings.Repeat("x", 32<<10)}} {
		if _, err := promptText(t, cs, "work_task", args); err == nil || !strings.Contains(err.Error(), "validation_failed") {
			t.Errorf("work_task with %d arguments: %v", len(args), err)
		}
	}
}

// TestOwnerQueueIsForWhoMayRecordTheAnswer: a caller who only reads neither sees owner_queue nor
// gets it; one who also relays, or holds admin, does, and only the relay is told on_behalf_of.
func TestOwnerQueueIsForWhoMayRecordTheAnswer(t *testing.T) {
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	for handle, row := range map[string]struct {
		caps          []domain.Capability
		sees, relayed bool
	}{
		"reader":  {caps: []domain.Capability{domain.CapRead}},
		"filer":   {caps: []domain.Capability{domain.CapRead, domain.CapProduce, domain.CapConsume}},
		"blind":   {caps: []domain.Capability{domain.CapRelay}},
		"relayer": {caps: []domain.Capability{domain.CapRead, domain.CapRelay}, sees: true, relayed: true},
		"admin":   {caps: []domain.Capability{domain.CapRead, domain.CapAdmin}, sees: true},
	} {
		cs := session(t, srv.URL, harness.Token(t, h, handle, row.caps, row.caps))
		if got := slices.Contains(promptNames(t, cs), "owner_queue"); got != row.sees {
			t.Errorf("%s sees owner_queue: %v, want %v", handle, got, row.sees)
		}
		res, err := cs.GetPrompt(context.Background(), &sdk.GetPromptParams{Name: "owner_queue"})
		if !row.sees {
			if err == nil || !strings.Contains(err.Error(), "forbidden") {
				t.Errorf("owner_queue for %s: %v", handle, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		text, _ := res.Messages[0].Content.(*sdk.TextContent)
		if text == nil || strings.Contains(text.Text, "on_behalf_of") != row.relayed || strings.Contains(text.Text, "comment_add") {
			t.Errorf("owner_queue for %s: %+v", handle, res.Messages[0].Content)
		}
	}
}
