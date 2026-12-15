package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// The task page /t/{key} (07#5, roadmap row W5-02): its handler reads every section through the
// core and hands the page one prop per section.

func TestGuestsAreSentFromTheTaskPageToLogin(t *testing.T) {
	tests.New(t).WithoutRedirects().Get("/t/ERG-1").AssertRedirect("/login")
}

// at walks a decoded page prop by map keys and list indexes, failing the test on a wrong shape.
func at(t *testing.T, v any, path ...any) any {
	t.Helper()
	for _, step := range path {
		switch s := step.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("%v is not an object at %q", v, s)
			}
			v = m[s]
		case int:
			l, ok := v.([]any)
			if !ok || s >= len(l) {
				t.Fatalf("%v is not a list with item %d", v, s)
			}
			v = l[s]
		}
	}
	return v
}

func count(t *testing.T, v any) int {
	t.Helper()
	l, ok := v.([]any)
	if !ok {
		t.Fatalf("%v is not a list", v)
	}
	return len(l)
}

func TestO03_AC1_TheTaskPageShowsEverySection(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	parent, task, other := fileRelatedTasks(t, client)

	props := pageObject(t, client.Get("/t/"+task.Key).AssertOK().AssertInertia("Task").Body).Props
	if props["missing"] != nil || count(t, props["problems"]) != 0 {
		t.Fatalf("missing %v, problems %v", props["missing"], props["problems"])
	}
	if at(t, props, "task", "key") != task.Key || at(t, props, "task", "owner_words") != "show me one task" {
		t.Errorf("task %v", props["task"])
	}
	if count(t, at(t, props, "relations", "parents")) != 1 || at(t, props, "relations", "parents", 0, "key") != parent.Key {
		t.Errorf("parents %v", at(t, props, "relations", "parents"))
	}
	if at(t, props, "relations", "links", 0, "other", "key") != other.Key {
		t.Errorf("links %v", at(t, props, "relations", "links"))
	}
	kinds := map[any]int{}
	entries := at(t, props, "timeline", "entries")
	for i := range count(t, entries) {
		kinds[at(t, entries, i, "kind")]++
	}
	if kinds["comment"] != 1 || kinds["event"] < 1 {
		t.Errorf("timeline kinds %v", kinds)
	}
	if at(t, props, "attachments", 0, "url") != "https://example.com/sketch" {
		t.Errorf("attachments %v", props["attachments"])
	}
	if b, _ := props["brief"].(string); !strings.Contains(b, "the page task") || props["tab"] != "task" {
		t.Errorf("brief %q, tab %v", b, props["tab"])
	}
	client.Get("/t/"+task.Key+"?tab=brief").AssertOK().AssertProp("tab", "brief")

	relatedPagesShowTheTask(t, client, parent, task, other)
}

// The task page is live on its own channel only (W5-04): a signal there refetches the page.
func TestTheTaskPageListensOnItsTaskChannel(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	_, task, _ := fileRelatedTasks(t, client)

	page := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body)
	if v := page.Props["version"]; v == nil || v != at(t, page.Props, "task", "version") {
		t.Errorf("version %v; want the task's, %v", v, at(t, page.Props, "task", "version"))
	}
	listeners := page.LiveProps["version"].Listeners
	if len(page.LiveProps) != 1 || len(listeners) != 1 || listeners[0].Channel.Name != "ergon.task."+task.ID.String() ||
		listeners[0].Channel.Type != "private" || listeners[0].Events[0] != "signal" {
		t.Errorf("live props %+v; want version alone on private ergon.task.%s", page.LiveProps, task.ID)
	}
	if missing := pageObject(t, client.Get("/t/ERG-99999").AssertOK().Body); len(missing.LiveProps) != 0 {
		t.Errorf("a missing task's page is live: %+v", missing.LiveProps)
	}
}

// relatedPagesShowTheTask: the linked task's page shows the link inbound, the parent's its child.
func relatedPagesShowTheTask(t *testing.T, client *laraveltest.Client, parent, task, other domain.Task) {
	t.Helper()
	otherPage := pageObject(t, client.Get("/t/"+other.Key).AssertOK().Body).Props
	if at(t, otherPage, "relations", "links", 0, "inbound") != true || at(t, otherPage, "relations", "links", 0, "other", "key") != task.Key {
		t.Errorf("other's links %v", at(t, otherPage, "relations", "links"))
	}
	parentPage := pageObject(t, client.Get("/t/"+parent.Key).AssertOK().Body).Props
	if count(t, at(t, parentPage, "relations", "children")) != 1 {
		t.Errorf("children %v", at(t, parentPage, "relations", "children"))
	}
}

// fileRelatedTasks files a parent, a task under it with a comment and a link, and the linked task.
func fileRelatedTasks(t *testing.T, client *laraveltest.Client) (parent, task, other domain.Task) {
	t.Helper()
	ctx := client.Context()
	core := services.From(ctx).Core
	file := func(fields domain.Input) domain.Task {
		got, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: fields})
		if err != nil {
			t.Fatalf("CreateTask %v: %v", fields, err)
		}
		return got
	}
	parent = file(domain.Input{"title": "the parent", "type": "group"})
	task = file(domain.Input{"title": "the page task", "owner_words": "show me one task", "goal": "a page", "parent_id": parent.ID})
	other = file(domain.Input{"title": "the other"})
	body := "a first note"
	if _, err := core.AddComment(ctx, ownerCaller, ops.CommentAdd{Task: task.Key, Comment: domain.CommentInput{Body: &body}}); err != nil {
		t.Fatalf("comment: %v", err)
	}
	if _, err := core.AddLink(ctx, ownerCaller, ops.LinkAdd{Link: domain.LinkInput{From: task.Key, To: other.Key, Kind: "related_to"}}); err != nil {
		t.Fatalf("link: %v", err)
	}
	if _, err := core.AddAttachment(ctx, ownerCaller, ops.AttachmentAdd{Task: task.Key, Attachment: domain.AttachmentInput{Kind: "link", URL: new("https://example.com/sketch")}}); err != nil {
		t.Fatalf("attachment: %v", err)
	}
	if _, err := core.BlockTask(ctx, ownerCaller, ops.TaskBlock{Task: task.Key, BlockedOn: new("the frame"), Reason: new("frame first")}); err != nil {
		t.Fatalf("block: %v", err)
	}
	return parent, task, other
}

// 07#3.7: an unknown key is not an error page; it says no such task.
func TestTheTaskPageSaysNoSuchTask(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	props := pageObject(t, client.ActingAs(&user).Get("/t/ERG-99999").AssertOK().AssertInertia("Task").Body).Props
	if props["task"] != nil || props["missing"] == nil || props["requested"] != "ERG-99999" {
		t.Errorf("props %v", props)
	}
}

// A login whose actor may not read gets the refusal in words, not an error page.
func TestTheTaskPageSaysWhatItMayNotRead(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	saved, err := services.From(ctx).Core.SaveActor(ctx, ownerCaller, ops.ActorSaveInput{Actor: domain.ActorSave{
		Handle: "writer-only", DisplayName: "Writer only", Kind: domain.ActorKind("agent"), AgentKind: new("claude"), Capabilities: []domain.Capability{domain.CapProduce},
	}})
	if err != nil {
		t.Fatalf("SaveActor: %v", err)
	}
	user := client.Create(factories.User, func(u *models.User) { u.ActorID = saved.Actor.ID.String() })

	props := pageObject(t, client.ActingAs(&user).Get("/t/ERG-1").AssertOK().AssertInertia("Task").Body).Props
	if props["task"] != nil || count(t, props["problems"]) != 1 {
		t.Errorf("props %v", props)
	}
}
