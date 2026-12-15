package feature_test

import (
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/handlers/taskpage"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The task page's actions (roadmap row W5-05): new task, comment, a status change with a reason,
// move up and down; a refusal comes back as the form's error in words.

func TestGuestsMayNotAct(t *testing.T) {
	tests.New(t).WithoutRedirects().Post("/tasks", url.Values{"title": {"x"}}).AssertRedirect("/login")
}

func TestTheOwnerFilesATaskAndOpensItsPage(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	client.Get("/new").AssertOK().AssertInertia("NewTask")

	resp := client.Post("/tasks", url.Values{"title": {"a task from the page"}, "owner_words": {"make it so"}})
	ctx := client.Context()
	page, err := services.From(ctx).Core.SearchTasks(ctx, ownerCaller, ops.TaskSearch{Phrase: "a task from the page", Limit: 5})
	if err != nil || len(page) != 1 {
		t.Fatalf("search %v %v", page, err)
	}
	got := page[0].Task
	resp.AssertRedirect("/t/" + got.Key)
	if got.Status != domain.StatusInbox || got.OwnerWords == nil || *got.OwnerWords != "make it so" {
		t.Errorf("filed %s %v", got.Status, got.OwnerWords)
	}
	client.Post("/tasks", url.Values{"title": {""}}).AssertStatus(302)
}

func TestTheTaskPageActs(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	file := func(title string) domain.Task {
		got, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": title}})
		if err != nil {
			t.Fatalf("CreateTask: %v", err)
		}
		return got
	}
	first, second := file("first in the inbox"), file("second in the inbox")

	props := pageObject(t, client.Get("/t/"+first.Key).AssertOK().Body).Props
	if count(t, props["menu"]) == 0 {
		t.Fatalf("menu %v", props["menu"])
	}

	noRedirects := client.WithoutRedirects()
	noRedirects.Post("/t/"+first.Key+"/comments", url.Values{"body": {"from the page"}}).AssertRedirect("/t/" + first.Key)
	comments, _ := core.ListComments(ctx, ownerCaller, ops.CommentList{Task: first.Key, Limit: 5})
	if len(comments.Comments) != 1 {
		t.Errorf("comments %v", comments.Comments)
	}

	noRedirects.Post("/t/"+first.Key+"/status", url.Values{"op": {"task.block"}, "reason": {"waiting on a reply"}, "blocked_on": {"the owner"}}).
		AssertRedirect("/t/" + first.Key)
	if got, _ := core.GetTask(ctx, ownerCaller, first.Key); got.Status != domain.StatusBlocked {
		t.Errorf("status %s, want blocked", got.Status)
	}
	// A move the state machine refuses comes back as the status form's error, in words.
	noRedirects.Post("/t/"+first.Key+"/status", url.Values{"op": {"task.reopen"}}).AssertStatus(302)
	if got, _ := core.GetTask(ctx, ownerCaller, first.Key); got.Status != domain.StatusBlocked {
		t.Errorf("status %s after a refused reopen", got.Status)
	}

	// first is blocked now, so the inbox holds second, then third; third moves up above second.
	third := file("third in the inbox")
	before, _ := core.GetTask(ctx, ownerCaller, third.Key)
	noRedirects.Post("/t/"+third.Key+"/move", url.Values{"direction": {"up"}, "version": {strconv.FormatInt(before.Version, 10)}}).AssertRedirect("/t/" + third.Key)
	list, err := core.ListTasks(ctx, ownerCaller, ops.TaskList{Query: domain.TaskQuery{Filter: domain.TaskFilter{Statuses: []domain.Status{domain.StatusInbox}}}, Limit: 200})
	order := keys(list.Tasks)
	i, j := slices.Index(order, third.Key), slices.Index(order, second.Key)
	if err != nil || i < 0 || j != i+1 {
		t.Errorf("order after move up: %v %v (want %s just before %s)", order, err, third.Key, second.Key)
	}
}

func keys(ts []domain.Task) []string {
	out := make([]string, 0, len(ts))
	for _, x := range ts {
		out = append(out, x.Key)
	}
	return out
}

func TestRefusalsAreInWords(t *testing.T) {
	cases := map[string]error{
		"A task that is done cannot do that. From done it can: task.reopen.": &domain.RefusalError{Code: domain.CodeInvalidTransition, Status: domain.StatusDone, Allowed: []string{"task.reopen"}},
		"The task changed since this page was loaded. Reload and try again.": &domain.RefusalError{Code: domain.CodeVersionConflict},
		"The reason is required. Reason: is required.":                       &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the reason is required", Fields: []domain.FieldProblem{{Field: "reason", Problem: "is required"}}},
	}
	for want, err := range cases {
		if got, ok := taskpage.Words(err); !ok || got != want {
			t.Errorf("Words = %q, want %q", got, want)
		}
	}
}
