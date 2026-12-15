package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// W5-08 (07#3.1, 07#3.2, 07#5 item 7, O-05): a held task shows its holder and lease state on the
// List's row and the Board's card, and the task page lists its attempts.

// claimFor files a ready task and claims it for a new agent holder, returning the task's key.
func claimFor(t *testing.T, client *laraveltest.Client, holder, title string) string {
	t.Helper()
	ctx := client.Context()
	core := services.From(ctx).Core
	asActor(ctx, t, holder, domain.CapRead, domain.CapConsume)
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": title, "goal": "hold me", "lane": "any", "project": "w508"}})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if _, err = core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: task.Key}); err != nil {
		t.Fatalf("ReadyTask: %v", err)
	}
	got, err := core.ClaimTask(ctx, ownerCaller, ops.QueueClaim{Task: new(task.Key), Holder: new(holder)})
	if err != nil || !got.Claimed {
		t.Fatalf("ClaimTask: %+v %v", got, err)
	}
	return task.Key
}

func TestAHeldTaskShowsItsHolderOnTheListAndTheBoard(t *testing.T) {
	client := ownerOnList(t)
	key := claimFor(t, client, "w508-list", "Held on the list")
	fileIn(t, client, "w508", "Not held", "normal")

	held := map[any]any{}
	items, _ := listPage(t, client, url.Values{"project": {"w508"}})["items"].([]any)
	for _, it := range items {
		row, _ := it.(map[string]any)
		held[row["key"]] = row["holder"]
		if row["key"] == key && row["lease_state"] != "live" {
			t.Errorf("lease state: want live, got %v", row["lease_state"])
		}
	}
	if len(held) != 2 || held[key] != "w508-list" {
		t.Errorf("holders on the list: %v", held)
	}

	props := pageObject(t, client.Get("/board").AssertOK().AssertInertia("Board").Body).Props
	found := false
	cols, _ := at(t, props, "board", "columns").([]any)
	for _, c := range cols {
		cards, _ := at(t, c, "items").([]any)
		for _, it := range cards {
			if row, _ := it.(map[string]any); row["key"] == key {
				found = row["holder"] == "w508-list"
			}
		}
	}
	if !found {
		t.Errorf("the held card has no holder on the board")
	}
}

func TestO05_AC1_TheTaskPageListsItsAttempts(t *testing.T) {
	client := ownerOnList(t)
	key := claimFor(t, client, "w508-page", "Held on its page")

	props := pageObject(t, client.Get("/t/"+key).AssertOK().AssertInertia("Task").Body).Props
	if count(t, props["attempts"]) != 1 {
		t.Fatalf("attempts: %v", props["attempts"])
	}
	if at(t, props, "attempts", 0, "holder") != "w508-page" || at(t, props, "attempts", 0, "number") != float64(1) {
		t.Errorf("attempt: %v", at(t, props, "attempts", 0))
	}
	if _, ok := at(t, props, "attempts", 0).(map[string]any)["contract_snapshot"]; !ok {
		t.Errorf("no contract snapshot key: %v", at(t, props, "attempts", 0))
	}
}

// W6-07 (07#3, O-08 criterion 4): rows, cards and the task page carry flags and attention, the frame
// carries the stuck count, and the List takes attention=stuck.
func TestFlagsAndTheStuckCountReachTheViews(t *testing.T) {
	client := ownerOnList(t)
	key := claimFor(t, client, "w607-flags", "Flagged views")

	items, _ := listPage(t, client, url.Values{"project": {"w508"}})["items"].([]any)
	seen := false
	for _, it := range items {
		if row, _ := it.(map[string]any); row["key"] == key {
			seen = true
			if _, ok := row["flags"].([]any); !ok || row["attention"] != "none" {
				t.Errorf("row flags %v attention %v", row["flags"], row["attention"])
			}
		}
	}
	if !seen {
		t.Fatalf("task %s not on the list", key)
	}
	if stuck := listPage(t, client, url.Values{"attention": {"stuck"}}); stuck["problem"] != "" || count(t, stuck["items"]) != 0 {
		t.Errorf("attention=stuck: %v", stuck)
	}

	props := pageObject(t, client.Get("/board").AssertOK().AssertInertia("Board").Body).Props
	if props["stuck"] != float64(0) {
		t.Errorf("the frame's stuck count: %v", props["stuck"])
	}
	page := pageObject(t, client.Get("/t/"+key).AssertOK().AssertInertia("Task").Body).Props
	if _, ok := at(t, page, "task", "flags").([]any); !ok || at(t, page, "task", "attention") != "none" {
		t.Errorf("task page flags %v attention %v", at(t, page, "task", "flags"), at(t, page, "task", "attention"))
	}
}
