package feature_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/models"
	"github.com/zbmowrey/ergon/services"
	"github.com/zbmowrey/ergon/tests"
)

// Waiting on me at /waiting (07#3.3, roadmap row W5-06): the approvals with approve and decline,
// the tasks in review, and both lists live on the instance channel.

// fileApproval files a task that needs the owner's approval and readies it, so it waits in
// needs_owner, reason approval (T-03), and returns its key.
func fileApproval(t *testing.T, client *laraveltest.Client, title string) string {
	t.Helper()
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{
		"title": title, "goal": "approve me", "lane": "any", "requires_approval": true,
	}})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	got, err := core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: task.Key})
	if err != nil {
		t.Fatalf("ReadyTask: %v", err)
	}
	if got.Status != domain.StatusNeedsOwner {
		t.Fatalf("readied task is %s, want needs_owner", got.Status)
	}
	return task.Key
}

func keysOf(t *testing.T, section any) map[any]bool {
	t.Helper()
	keys := map[any]bool{}
	items := at(t, section, "items")
	for i := range count(t, items) {
		keys[at(t, items, i, "key")] = true
	}
	return keys
}

func TestGuestsAreSentFromWaitingToLogin(t *testing.T) {
	tests.New(t).WithoutRedirects().Get("/waiting").AssertRedirect("/login")
}

func TestWaitingListsApprovalsAndLivesOnTheInstanceChannel(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	key := fileApproval(t, client, "waits for approval")
	plain := fileTask(t, client)

	page := pageObject(t, client.Get("/waiting").AssertOK().AssertInertia("Waiting").Body)
	approvals := keysOf(t, page.Props["approvals"])
	if !approvals[key] {
		t.Errorf("approvals %v lack %s", page.Props["approvals"], key)
	}
	if approvals[plain] {
		t.Errorf("an inbox task is listed as an approval")
	}
	if at(t, page.Props, "review", "problem") != "" {
		t.Errorf("review problem %v", at(t, page.Props, "review", "problem"))
	}
	for _, prop := range []string{"approvals", "review", "counts"} {
		listeners := page.LiveProps[prop].Listeners
		if len(listeners) != 1 || listeners[0].Channel.Name != "ergon.instance" {
			t.Errorf("%s listens on %+v; want ergon.instance", prop, listeners)
		}
	}
}

// A user whose actor may not read sees the refusal in words in each list, not an error page.
func TestWaitingShowsARefusalInWords(t *testing.T) {
	client := tests.New(t)
	actor := blindActor(t, client).ID.String()
	blind := client.Create(factories.User, func(u *models.User) { u.ActorID = actor })

	res := client.ActingAs(&blind).WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Partial-Component", "Waiting").
		WithHeader("X-Inertia-Partial-Data", "approvals,review,questions").Get("/waiting")
	var page struct {
		Props map[string]any `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.AssertOK().Body), &page); err != nil {
		t.Fatalf("the partial reload is not JSON: %v", err)
	}
	props := page.Props
	for _, prop := range []string{"approvals", "review", "questions"} {
		if problem, _ := at(t, props, prop, "problem").(string); problem == "" || count(t, at(t, props, prop, "items")) != 0 {
			t.Errorf("%s: %v; want a refusal and no rows", prop, props[prop])
		}
	}
}

func TestApproveAndDeclineFromWaiting(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	client = client.ActingAs(&user)
	core := services.From(client.Context()).Core
	approve, decline := fileApproval(t, client, "approve this"), fileApproval(t, client, "decline this")

	client.WithoutRedirects().Post("/waiting/"+approve+"/decide", url.Values{"decision": {"approved"}, "note": {"go"}}).
		AssertRedirect("/waiting")
	client.WithoutRedirects().Post("/waiting/"+decline+"/decide", url.Values{"decision": {"declined"}, "note": {"not now"}}).
		AssertRedirect("/waiting")

	got, err := core.GetTask(client.Context(), ownerCaller, approve)
	if err != nil || got.ApprovedAt == nil || got.Status == domain.StatusNeedsOwner {
		t.Errorf("approved task: %+v, %v", got, err)
	}
	got, err = core.GetTask(client.Context(), ownerCaller, decline)
	if err != nil || got.Status != domain.StatusInbox || got.StatusReason == nil || *got.StatusReason != domain.ReasonApprovalDeclined {
		t.Errorf("declined task: %+v, %v", got, err)
	}

	// A second decision is refused by the core; the page says so rather than failing.
	client.WithoutRedirects().Post("/waiting/"+decline+"/decide", url.Values{"decision": {"approved"}}).
		AssertRedirect("/waiting")
	// A decision that is neither word is a validation failure, not a call to the core.
	client.WithoutRedirects().Post("/waiting/"+approve+"/decide", url.Values{"decision": {"maybe"}}).AssertStatus(302)
}
