package feature_test

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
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

func TestO14_AC1_TheTaskPageActs(t *testing.T) {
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
	if menu := fmt.Sprint(props["menu"]); menu != "[task.ready task.block task.close task.drop]" {
		t.Fatalf("an inbox task's menu %v", menu)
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

func TestO15_AC2_RefusalsAreInWords(t *testing.T) {
	cases := map[string]error{
		"A task that is done cannot do that. From done it can: task.reopen.":                                               &domain.RefusalError{Code: domain.CodeInvalidTransition, Status: domain.StatusDone, Allowed: []string{"task.reopen"}},
		"A task that is blocked cannot do that. From blocked it can: nothing.":                                             &domain.RefusalError{Code: domain.CodeInvalidTransition, Status: domain.StatusBlocked},
		"The task changed since this page was loaded. Reload and try again.":                                               &domain.RefusalError{Code: domain.CodeVersionConflict},
		"Someone is working on this task (claude-1), so it cannot change now. Wait for the attempt to end, or release it.": &domain.RefusalError{Code: domain.CodeTaskHeld, Holder: "claude-1"},
		"The task is not ready to start yet; it lacks: goal, lane.":                                                        &domain.RefusalError{Code: domain.CodeNotReady, Missing: []string{"goal", "lane"}},
		"You may not do that (it needs the produce capability).":                                                           &domain.RefusalError{Code: domain.CodeForbidden, Capability: domain.CapProduce},
		"The reason is required. Reason: is required.":                                                                     &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the reason is required", Fields: []domain.FieldProblem{{Field: "reason", Problem: "is required"}}},
		"": &domain.RefusalError{Code: domain.CodeNotFound},
	}
	for want, err := range cases {
		if got, ok := taskpage.Words(err); !ok || got != want {
			t.Errorf("Words = %q, want %q", got, want)
		}
	}
	if _, ok := taskpage.Words(errors.New("not a refusal")); ok {
		t.Error("an error that is not a refusal has words")
	}
}

// Every item of the status menu, each from a status it is offered in, through the page.
func TestTheStatusMenuWalksATask(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "walked", "goal": "g", "lane": domain.LaneAny}})
	if err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		form url.Values
		want domain.Status
	}{
		{url.Values{"op": {"task.ready"}}, domain.StatusReady},
		{url.Values{"op": {"task.unready"}, "reason": {"not yet"}}, domain.StatusInbox},
		{url.Values{"op": {"task.block"}, "reason": {"wait"}}, domain.StatusBlocked},
		{url.Values{"op": {"task.unblock"}}, domain.StatusInbox},
		{url.Values{"op": {"task.close"}, "reason": {"did it"}}, domain.StatusDone},
		{url.Values{"op": {"task.reopen"}, "ready": {"1"}}, domain.StatusReady},
		{url.Values{"op": {"task.drop"}, "resolution": {"wont_do"}, "reason": {"no"}}, domain.StatusDropped},
		{url.Values{"op": {"task.reopen"}}, domain.StatusInbox},
		{url.Values{"op": {"task.nope"}}, domain.StatusInbox},  // not in the menu: refused by the form's rules
		{url.Values{"op": {"task.close"}}, domain.StatusInbox}, // no reason: refused in words
	}
	for i, s := range steps {
		client.Post("/t/"+task.Key+"/status", s.form).AssertStatus(302)
		if got, _ := core.GetTask(ctx, ownerCaller, task.Key); got.Status != s.want {
			t.Fatalf("step %d %v: status %s, want %s", i, s.form, got.Status, s.want)
		}
	}
}

// O-15 criterion 6: the task page deletes a closed task with a reason, which leaves the count and
// offers restore, and restore brings it back as it was.
func TestO15_AC6_TheTaskPageDeletesAndRestoresAClosedTask(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "filed twice", "project": "w517-delete"}})
	if err != nil {
		t.Fatal(err)
	}
	page := client.WithoutRedirects()
	page.Post("/t/"+task.Key+"/status", url.Values{"op": {"task.close"}, "reason": {"done"}}).AssertStatus(302)
	if menu := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props["menu"]; !strings.Contains(fmt.Sprint(menu), "task.delete") {
		t.Errorf("a closed task's menu %v; want task.delete", menu)
	}
	page.Post("/t/"+task.Key+"/status", url.Values{"op": {"task.delete"}}).AssertStatus(302) // no reason: refused
	page.Post("/t/"+task.Key+"/status", url.Values{"op": {"task.delete"}, "reason": {"filed twice"}}).AssertStatus(302)
	listed := func() int { // other tests leave tasks behind (B5): count this test's project only
		page, _ := core.ListTasks(ctx, ownerCaller, ops.TaskList{Query: domain.TaskQuery{Filter: domain.TaskFilter{Projects: []string{"w517-delete"}, IncludeClosed: true}}})
		return len(page.Tasks)
	}
	if n := listed(); n != 0 {
		t.Errorf("task.list lists %d tasks after the delete; want 0", n)
	}
	if menu := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props["menu"]; !strings.Contains(fmt.Sprint(menu), "task.restore") {
		t.Errorf("a deleted task's menu %v; want task.restore", menu)
	}
	page.Post("/t/"+task.Key+"/status", url.Values{"op": {"task.restore"}}).AssertStatus(302)
	if n := listed(); n != 1 {
		t.Errorf("task.list lists %d tasks after the restore; want 1", n)
	}
	if got, _ := core.GetTask(ctx, ownerCaller, task.Key); got.DeletedAt != nil || got.Status != domain.StatusDone {
		t.Errorf("after the restore: deleted_at %v, status %s; want live and done", got.DeletedAt, got.Status)
	}
}

func TestTheActionsSayWhatTheyCannotDo(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user).WithoutRedirects()
	ctx := client.Context()
	core := services.From(ctx).Core

	client.Post("/tasks", url.Values{"title": {strings.Repeat("long ", 400)}}).AssertStatus(302)
	client.Post("/t/ERG-99999/comments", url.Values{"body": {"to nowhere"}}).AssertStatus(302)
	client.Post("/t/ERG-99999/comments", url.Values{"body": {""}}).AssertStatus(302)
	client.Post("/t/ERG-99999/move", url.Values{"direction": {"up"}}).AssertStatus(302)
	client.Post("/t/ERG-99999/move", url.Values{"direction": {"sideways"}}).AssertStatus(302)

	// The newest task of a status is at its bottom: down says so; up then down puts it back.
	for _, title := range []string{"the older", "the newest"} {
		if _, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": title}}); err != nil {
			t.Fatal(err)
		}
	}
	hits, err := core.SearchTasks(ctx, ownerCaller, ops.TaskSearch{Phrase: "the newest", Limit: 1})
	if err != nil || len(hits) != 1 {
		t.Fatalf("search %v %v", hits, err)
	}
	last := hits[0].Task
	client.Post("/t/"+last.Key+"/move", url.Values{"direction": {"down"}, "version": {"1"}}).AssertStatus(302)
	client.Post("/t/"+last.Key+"/move", url.Values{"direction": {"up"}, "version": {"not a number"}}).AssertRedirect("/t/" + last.Key)
	moved, _ := core.GetTask(ctx, ownerCaller, last.Key)
	client.Post("/t/"+last.Key+"/move", url.Values{"direction": {"down"}, "version": {strconv.FormatInt(moved.Version-1, 10)}}).AssertStatus(302) // stale
	client.Post("/t/"+last.Key+"/move", url.Values{"direction": {"down"}, "version": {strconv.FormatInt(moved.Version, 10)}}).AssertRedirect("/t/" + last.Key)
	if got, _ := core.GetTask(ctx, ownerCaller, last.Key); got.Version != moved.Version+1 {
		t.Errorf("version %d after moving down, want %d", got.Version, moved.Version+1)
	}
}
