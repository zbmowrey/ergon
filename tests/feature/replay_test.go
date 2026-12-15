package feature_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// Replay on reconnect (07#6 LV-5): every view carries the seq it was read at, and /frame/since
// counts the events after it.
func TestTheFrameCountsTheEventsMissedSinceTheViewsSeq(t *testing.T) {
	client := ownerOnList(t)
	fileIn(t, client, "w513-replay", "before", "normal")
	props := pageObject(t, client.Get("/tasks").AssertOK().Body).Props
	seq, ok := props["seq"].(float64)
	if !ok || seq <= 0 {
		t.Fatalf("seq prop: %v", props["seq"])
	}
	at := strconv.FormatInt(int64(seq), 10)
	gap := func(q string) boardGap {
		var g boardGap
		if err := json.Unmarshal([]byte(client.Get("/frame/since?seq="+q).AssertOK().Body), &g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	if g := gap(at); g.Events != 0 || g.Reload {
		t.Fatalf("nothing missed: %+v", g)
	}
	fileIn(t, client, "w513-replay", "after", "normal")
	if g := gap(at); g.Events == 0 || g.Reload || g.High <= int64(seq) {
		t.Fatalf("one task missed: %+v", g)
	}
	// A gap over 500 events reloads the whole view.
	task, err := services.From(client.Context()).Core.CreateTask(client.Context(), ownerCaller, ops.TaskInput{Fields: domain.Input{"title": "busy"}})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 501 {
		body := "note " + strconv.Itoa(i)
		in := ops.CommentAdd{Task: task.Key, Comment: domain.CommentInput{Body: &body}}
		if _, err := services.From(client.Context()).Core.AddComment(client.Context(), ownerCaller, in); err != nil {
			t.Fatal(err)
		}
	}
	if g := gap(at); !g.Reload || g.Events <= 500 {
		t.Fatalf("a large gap: %+v", g)
	}
	if g := gap("nope"); !g.Reload {
		t.Fatalf("a bad seq reloads: %+v", g)
	}
}

type boardGap struct {
	Events int   `json:"events"`
	High   int64 `json:"high"`
	Reload bool  `json:"reload"`
}
