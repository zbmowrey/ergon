package feature_test

import (
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Criterion tests of phase 5's stories that no view test already carried (roadmap row W5-16).

// waitingQuestions is the keys of the open questions Waiting on me lists.
func waitingQuestions(t *testing.T, props map[string]any) []string {
	t.Helper()
	items, _ := at(t, props, "questions", "items").([]any)
	keys := make([]string, 0, len(items))
	for i := range items {
		key, _ := at(t, items, i, "key").(string)
		keys = append(keys, key)
	}
	return keys
}

// O-10 criterion 3: an answer recorded by Conductor (the core, as the owner's relay would) takes the
// question off Waiting on me and the task out of needs_owner, which the waiting count reads; the list
// listens on the instance channel, so an open page refetches it (O10_AC5).
func TestO10_AC3_AnAnsweredQuestionLeavesWaitingOnMe(t *testing.T) {
	client := ownerOnList(t)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, question := askOn(t, client)

	before := pageObject(t, client.Get("/waiting").AssertOK().Body).Props
	if !strings.Contains(strings.Join(waitingQuestions(t, before), " "), question) {
		t.Fatalf("the open question %s is not on Waiting on me: %v", question, before["questions"])
	}
	if _, err := core.AnswerQuestion(ctx, ownerCaller, ops.QuestionAnswer{Question: question, Answer: new("Go right."), ChosenOption: new("b")}); err != nil {
		t.Fatalf("AnswerQuestion: %v", err)
	}
	after := pageObject(t, client.Get("/waiting").AssertOK().Body).Props
	for _, key := range waitingQuestions(t, after) {
		if key == question {
			t.Errorf("the answered question %s is still on Waiting on me", question)
		}
	}
	if got, _ := core.GetTask(ctx, ownerCaller, task); got.Status == domain.StatusNeedsOwner {
		t.Errorf("the task still waits on the owner after its answer")
	}
}

// S-16 criteria 1 and 3: with no socket server at all (tests.New sets BROADCAST_CONNECTION=discard,
// so the pages share no Reverb key and Echo takes its null broadcaster), every page loads and every
// kind of edit the pages make succeeds.
func TestS16_AC1_S16_AC3_EveryPageLoadsAndEveryEditWorksWithNoSocketServer(t *testing.T) {
	client := ownerOnList(t)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "no socket"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{"/tasks", "/board", "/waiting", "/new", "/t/" + task.Key} {
		client.Get(page).AssertOK().AssertProp("echo.key", "")
	}

	post := client.WithoutRedirects()
	v := strconv.FormatInt(task.Version, 10)
	post.Post("/t/"+task.Key+"/fields", url.Values{"field": {"title"}, "value": {"no socket, edited"}, "version": {v}}).AssertRedirect("/t/" + task.Key)
	post.Post("/t/"+task.Key+"/comments", url.Values{"body": {"still works"}}).AssertRedirect("/t/" + task.Key)
	post.Post("/board/"+task.Key+"/move", url.Values{"to": {"blocked"}, "reason": {"no socket"}}).AssertRedirect("/board")

	got, err := core.GetTask(ctx, ownerCaller, task.Key)
	if err != nil || got.Title != "no socket, edited" || got.Status != domain.StatusBlocked {
		t.Errorf("after the edits: %+v %v", got, err)
	}
	if page, _ := core.ListComments(ctx, ownerCaller, ops.CommentList{Task: task.Key, Limit: 5}); len(page.Comments) != 1 {
		t.Errorf("comments %v", page.Comments)
	}
}

// S-30 criterion 1: the automated WCAG 2.2 AA test is TS-10 (tools/browser/ts10.mjs, run by `just
// browser` inside `just check`, so in CI): axe-core audits each view on made-up tasks. This keeps it
// auditing every view and running in check.
func TestS30_AC1_TheBrowserPathAuditsEveryViewForWCAG22AA(t *testing.T) {
	script, err := os.ReadFile("../../tools/browser/ts10.mjs")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"'wcag22aa'", "audit(page, 'sign-in')", "audit(page, 'List')", "audit(page, 'Board')", "audit(page, 'Waiting on me')", "audit(page, 'New task')", "audit(page, 'Settings')", "audit(page, 'Workers')", "audit(page, 'Flow')", "audit(page, 'task page')"} {
		if !strings.Contains(string(script), want) {
			t.Errorf("TS-10 lacks %s", want)
		}
	}
	justfile, err := os.ReadFile("../../justfile")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(justfile), "\n") {
		if strings.HasPrefix(line, "check:") && !slices.Contains(strings.Fields(line), "browser") {
			t.Errorf("just check does not run the browser path: %s", line)
		}
	}
}
