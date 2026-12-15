package feature_test

import (
	"testing"
)

// The Board at /board (07#3.2, W5-03): nine columns in status order, each with its cards, and the
// lanes for the swimlanes. Counts come from the frame's counts prop (W5-01).
func TestO07_AC1_TheBoardHasAColumnPerStatusWithItsCards(t *testing.T) {
	client := ownerOnList(t)
	fileIn(t, client, "w503-board", "On the board", "normal")

	body := client.Get("/board").AssertOK().AssertInertia("Board").Body
	props := pageObject(t, body).Props
	board, ok := props["board"].(map[string]any)
	if !ok {
		t.Fatalf("no board prop: %v", props)
	}
	cols, _ := board["columns"].([]any)
	if len(cols) != 9 {
		t.Fatalf("want 9 columns, got %d", len(cols))
	}
	first, _ := cols[0].(map[string]any)
	if first["status"] != "inbox" {
		t.Errorf("first column: want inbox, got %v", first["status"])
	}
	items, _ := first["items"].([]any)
	found := false
	for _, it := range items {
		if row, _ := it.(map[string]any); row["title"] == "On the board" {
			found = true
		}
	}
	if !found {
		t.Errorf("the filed task is not in the inbox column: %v", items)
	}
	if _, ok := props["lanes"]; !ok {
		t.Errorf("no lanes prop")
	}
	if _, ok := props["counts"]; !ok {
		t.Errorf("no counts prop")
	}
}
