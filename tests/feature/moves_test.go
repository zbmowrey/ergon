package feature_test

import (
	"net/url"
	"slices"
	"testing"

	"github.com/zbmowrey/ergon/handlers/board"
	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Moving a card on the Board (07#9.3, W5-13; O-16 criterion 1): a reorder next to a neighbour, a move to another
// column as its one operation, and a move the board does not offer refused with the card in place.
func TestO16_AC1_O11_AC2_TheBoardMovesCards(t *testing.T) {
	client := ownerOnList(t)
	ctx := client.Context()
	core := services.From(ctx).Core
	mk := func(title string) domain.Task {
		task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": title}})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	a, b := mk("first"), mk("second")

	props := pageObject(t, client.Get("/board").AssertOK().Body).Props
	if _, ok := props["targets"].(map[string]any); !ok {
		t.Fatalf("no targets prop: %v", props["targets"])
	}

	post := client.WithoutRedirects()
	// A reorder: b goes before a.
	post.Post("/board/"+b.Key+"/move", url.Values{"to": {"inbox"}, "before": {a.Key}}).AssertRedirect("/board")
	page, err := core.ListTasks(ctx, ownerCaller, ops.TaskList{Query: domain.TaskQuery{Filter: domain.TaskFilter{Statuses: []domain.Status{domain.StatusInbox}}}, Limit: ops.PageMax})
	keys := []string{}
	for _, x := range page.Tasks {
		keys = append(keys, x.Key)
	}
	if err != nil || slices.Index(keys, b.Key) < 0 || slices.Index(keys, b.Key) > slices.Index(keys, a.Key) {
		t.Fatalf("after the reorder: %v %v", err, keys)
	}
	// The history records the reorder as the owner's (O-16 criterion 1; O-11 criterion 2: who changed the order).
	history, err := core.TaskHistory(ctx, ownerCaller, b.Key, ops.Page{Limit: 20})
	if err != nil || !slices.ContainsFunc(history.Events, func(e domain.Event) bool {
		return e.Action == ops.OpTaskMove && e.Actor == domain.OwnerActorID()
	}) {
		t.Fatalf("no task.move by the owner in the history: %v %v", err, history.Events)
	}
	// Drop with a resolution and a reason, then reopen it to the inbox; swimlanes kept.
	post.Post("/board/"+a.Key+"/move", url.Values{"to": {"dropped"}, "resolution": {"wont_do"}, "reason": {"not needed"}}).AssertRedirect("/board")
	if got, _ := core.GetTask(ctx, ownerCaller, a.Key); got.Status != domain.StatusDropped {
		t.Fatalf("after drop: %s", got.Status)
	}
	post.Post("/board/"+a.Key+"/move", url.Values{"to": {"inbox"}, "reason": {"needed after all"}, "by": {"lane"}}).AssertRedirect("/board?by=lane")
	// O-18 criterion 1: swimlanes by holder are kept the same way.
	post.Post("/board/"+a.Key+"/move", url.Values{"to": {"inbox"}, "before": {b.Key}, "by": {"holder"}}).AssertRedirect("/board?by=holder")
	if got, _ := core.GetTask(ctx, ownerCaller, a.Key); got.Status != domain.StatusInbox {
		t.Fatalf("after reopen: %s", got.Status)
	}
	// Block asks for a reason; then unblock by dragging back.
	post.Post("/board/"+a.Key+"/move", url.Values{"to": {"blocked"}, "reason": {"waiting on a vendor"}}).AssertRedirect("/board")
	post.Post("/board/"+a.Key+"/move", url.Values{"to": {"inbox"}}).AssertRedirect("/board")
	if got, _ := core.GetTask(ctx, ownerCaller, a.Key); got.Status == domain.StatusBlocked {
		t.Fatalf("still blocked after unblock")
	}
	// Moves the board does not offer are refused and nothing changes.
	post.Post("/board/"+b.Key+"/move", url.Values{"to": {"done"}}).AssertStatus(302)
	post.Post("/board/"+b.Key+"/move", url.Values{"to": {"in_progress"}}).AssertStatus(302)
	post.Post("/board/"+b.Key+"/move", url.Values{"to": {"inbox"}}).AssertStatus(302)
	post.Post("/board/"+b.Key+"/move", url.Values{"to": {"nowhere"}}).AssertStatus(302)
	if got, _ := core.GetTask(ctx, ownerCaller, b.Key); got.Status != domain.StatusInbox {
		t.Fatalf("a refused move changed the task: %s", got.Status)
	}
}

// The other steps of 9.3: approve, accept and request changes on review, take back a held task,
// ready and unready; a task waiting on a question is not approved by a drag.
func TestTheBoardMovesWaitingAndHeldCards(t *testing.T) {
	client := ownerOnList(t)
	ctx := client.Context()
	core := services.From(ctx).Core
	post := client.WithoutRedirects()
	move := func(key string, v url.Values) { post.Post("/board/"+key+"/move", v).AssertRedirect("/board") }
	status := func(key string) domain.Status {
		got, err := core.GetTask(ctx, ownerCaller, key)
		if err != nil {
			t.Fatal(err)
		}
		return got.Status
	}

	approval := fileApproval(t, client, "approve by drag")
	for _, version := range []string{"", "1"} {
		post.Post("/board/"+approval+"/move", url.Values{"to": {"ready"}, "version": {version}})
		if status(approval) != domain.StatusNeedsOwner {
			t.Fatal("approved from a missing or stale card version")
		}
	}
	move(approval, url.Values{"to": {"ready"}, "version": {"2"}})
	if s := status(approval); s != domain.StatusReady {
		t.Errorf("approved: %s", s)
	}
	move(approval, url.Values{"to": {"inbox"}})
	if s := status(approval); s != domain.StatusInbox {
		t.Errorf("unreadied: %s", s)
	}

	asked, _ := askOn(t, client)
	post.Post("/board/"+asked+"/move", url.Values{"to": {"ready"}}).AssertStatus(302)
	if s := status(asked); s != domain.StatusNeedsOwner {
		t.Errorf("a question was approved by a drag: %s", s)
	}

	accepted := inReview(t, client)
	move(accepted, url.Values{"to": {"done"}})
	if s := status(accepted); s != domain.StatusDone {
		t.Errorf("accepted: %s", s)
	}
	sentBack := inReview(t, client)
	move(sentBack, url.Values{"to": {"ready"}, "reason": {"add tests"}})
	if s := status(sentBack); s == domain.StatusInReview {
		t.Errorf("still in review after request changes")
	}

	held := claimFor(t, client, "w513-holder", "take me back")
	move(held, url.Values{"to": {"ready"}, "reason": {"owner needs it"}})
	if s := status(held); s != domain.StatusReady {
		t.Errorf("released: %s", s)
	}
	move(held, url.Values{"to": {"inbox"}})
	move(held, url.Values{"to": {"ready"}})
	if s := status(held); s != domain.StatusReady {
		t.Errorf("readied from the inbox: %s", s)
	}
}

func TestBoardTargetsNeverOfferTheConsumersStatuses(t *testing.T) {
	for from, tos := range board.Targets() {
		for _, to := range tos {
			if to == "claimed" || to == "in_progress" || to == "needs_owner" || to == from {
				t.Errorf("%s offers %s", from, to)
			}
		}
	}
}
