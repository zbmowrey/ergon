package feature_test

import (
	"net/url"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Criterion tests of phase 5's last stories (W5-17, decision W5-17b): behaviour built in earlier
// rows that no test named yet.

// O-04 criterion 5: a task with no change since it was filed has one history entry, its filing.
func TestO04_AC5_AnUnchangedTaskShowsTheFilingEntryOnly(t *testing.T) {
	client := ownerOnList(t)
	task, err := services.From(client.Context()).Core.CreateTask(client.Context(), ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "just filed"}})
	if err != nil {
		t.Fatal(err)
	}
	timeline, _ := pageObject(t, client.Get("/t/"+task.Key).AssertOK().Body).Props["timeline"].(map[string]any)
	entries, _ := timeline["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("the history of an unchanged task has %d entries; want the filing only: %v", len(entries), entries)
	}
	if first, _ := entries[0].(map[string]any); first["action"] != ops.OpTaskCreate {
		t.Errorf("the one entry is %v; want task.create", first)
	}
}

// O-06 criterion 2 and O-07 criterion 2: the List and the Board read again on a signal (S-15), and
// that read puts a task into the filtered List, or out of it, and its card into its new column.
func TestO06_AC2_O07_AC2_AChangeMovesTheRowAndTheCard(t *testing.T) {
	client := ownerOnList(t)
	ctx := client.Context()
	core := services.From(ctx).Core
	task, err := core.CreateTask(ctx, ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "moves live", "project": "w517-live", "goal": "g", "lane": domain.LaneAny}})
	if err != nil {
		t.Fatal(err)
	}
	ready := url.Values{"project": {"w517-live"}, "status": {"ready"}}
	if got := titles(t, listPage(t, client, ready)); len(got) != 0 {
		t.Fatalf("status=ready before the change: %v", got)
	}
	if _, err = core.ReadyTask(ctx, ownerCaller, ops.TaskReady{Task: task.Key}); err != nil {
		t.Fatal(err)
	}
	if got := titles(t, listPage(t, client, ready)); !slices.Equal(got, []string{"moves live"}) {
		t.Errorf("status=ready after the task entered it: %v", got)
	}
	if col := boardColumn(t, client, "ready"); !slices.Contains(col, "moves live") || slices.Contains(boardColumn(t, client, "inbox"), "moves live") {
		t.Errorf("the card is not in the ready column alone: ready %v", col)
	}
	if _, err = core.UnreadyTask(ctx, ownerCaller, ops.TaskUnready{Task: task.Key}); err != nil {
		t.Fatal(err)
	}
	if got := titles(t, listPage(t, client, ready)); len(got) != 0 {
		t.Errorf("status=ready after the task left it: %v", got)
	}
}

// boardColumn is the titles of the cards /board draws in the column of status.
func boardColumn(t *testing.T, client *laraveltest.Client, status string) []string {
	t.Helper()
	board, _ := pageObject(t, client.Get("/board").AssertOK().Body).Props["board"].(map[string]any)
	cols, _ := board["columns"].([]any)
	out := []string{}
	for _, c := range cols {
		col, _ := c.(map[string]any)
		if col["status"] != status {
			continue
		}
		items, _ := col["items"].([]any)
		for _, it := range items {
			row, _ := it.(map[string]any)
			title, _ := row["title"].(string)
			out = append(out, title)
		}
	}
	return out
}
