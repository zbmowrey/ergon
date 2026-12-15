package feature_test

import (
	"net/url"
	"testing"
)

// boardColumns is the Board's columns for /board?query, by status.
func boardColumns(t *testing.T, query url.Values) map[string]map[string]any {
	t.Helper()
	client := ownerOnList(t)
	fileIn(t, client, "w517-board-a", "Kept by the filter", "high")
	fileIn(t, client, "w517-board-a", "Also kept", "low")
	fileIn(t, client, "w517-board-b", "Filtered out", "high")
	body := client.Get("/board?" + query.Encode()).AssertOK().AssertInertia("Board").Body
	board, _ := pageObject(t, body).Props["board"].(map[string]any)
	cols, _ := board["columns"].([]any)
	out := map[string]map[string]any{}
	for _, c := range cols {
		col, _ := c.(map[string]any)
		status, _ := col["status"].(string)
		out[status] = col
	}
	return out
}

func cardTitles(col map[string]any) []string {
	items, _ := col["items"].([]any)
	out := []string{}
	for _, it := range items {
		row, _ := it.(map[string]any)
		title, _ := row["title"].(string)
		out = append(out, title)
	}
	return out
}

// W5-17: the Board takes the List's filters from its address; its column counts follow them.
func TestO07_AC5_TheBoardFiltersLikeTheListAndCountsFollow(t *testing.T) {
	cols := boardColumns(t, url.Values{"project": {"w517-board-a"}, "priority": {"high"}})
	inbox := cols["inbox"]
	if got := cardTitles(inbox); len(got) != 1 || got[0] != "Kept by the filter" {
		t.Fatalf("inbox cards: want only the matching task, got %v", got)
	}
	if n, _ := inbox["count"].(float64); n != 1 {
		t.Errorf("inbox count: want 1 (the filter's), got %v", inbox["count"])
	}
	if n, ok := cols["ready"]["count"].(float64); !ok || n != 0 {
		t.Errorf("ready count: want 0 when filtered, got %v", cols["ready"]["count"])
	}
}

func TestO07_AC5_AStatusFilterLeavesTheOtherColumnsEmpty(t *testing.T) {
	cols := boardColumns(t, url.Values{"project": {"w517-board-a"}, "status": {"ready"}})
	if got := cardTitles(cols["inbox"]); len(got) != 0 {
		t.Errorf("inbox: want no cards under status=ready, got %v", got)
	}
}

func TestO02_AC4_AnUnknownFilterValueDoesNotFailTheView(t *testing.T) {
	cols := boardColumns(t, url.Values{"tag": {"w517-deleted-tag"}})
	if _, ok := cols["inbox"]; !ok {
		t.Fatalf("the Board failed under an unknown tag: %v", cols)
	}
	if got := cardTitles(cols["inbox"]); len(got) != 0 {
		t.Errorf("inbox under an unknown tag: want none, got %v", got)
	}
}

// A filter the Board cannot read is the page's problem in words, not a failed view.
func TestO07_AC5_AFilterTheBoardCannotReadShowsAProblem(t *testing.T) {
	client := ownerOnList(t)
	body := client.Get("/board?" + url.Values{"priority": {"sideways"}}.Encode()).AssertOK().AssertInertia("Board").Body
	board, _ := pageObject(t, body).Props["board"].(map[string]any)
	if p, _ := board["problem"].(string); p == "" {
		t.Fatalf("priority=sideways: want a problem, got %v", board)
	}
	if cols, _ := board["columns"].([]any); len(cols) != 0 {
		t.Errorf("priority=sideways: want no columns, got %v", cols)
	}
}
