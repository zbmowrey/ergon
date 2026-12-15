package ops_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// W6-04 (AG-1, AG-2, AG-4; O-09 criteria 1 and 2): with too few completed stays the slow flag is
// the fixed one and says "(default threshold)"; the samples are kept for 10 minutes, then read
// again, and the slow line moves to twice their median.
func TestO09_AC2_SlowFollowsCompletedStaysAfterTheRefresh(t *testing.T) {
	r := newQueueRig(t)
	h, ctx := r.h, r.ctx
	if _, err := h.SetSetting(ctx, ownerOnUI, ops.SettingSetInput{Key: "flow.aging.min_samples", Value: json.RawMessage("2")}); err != nil {
		t.Fatal(err)
	}
	file := func(title string) domain.Task {
		tk, err := h.CreateTask(ctx, ownerOnUI, ops.TaskInput{Fields: domain.Input{"title": title, "goal": "g", "lane": "sonnet"}})
		if err != nil {
			t.Fatal(err)
		}
		return tk
	}
	waiting, a, b := file("waiting"), file("a"), file("b")
	message := func() string {
		t.Helper()
		got, err := h.GetTaskWith(ctx, ownerOnUI, waiting.Key, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Flags.Flags) == 0 {
			return ""
		}
		return got.Flags.Flags[0].Message
	}
	h.Clock.Advance(72 * time.Hour)
	if got := message(); got != "inbox 3 d, slow after 2 d (default threshold)" {
		t.Errorf("no stays yet: %q; want the fixed line, said to be the default", got)
	}
	for _, tk := range []domain.Task{a, b} {
		if _, err := h.ReadyTask(ctx, ownerOnUI, ops.TaskReady{Task: tk.Key}); err != nil {
			t.Fatal(err)
		}
	}
	h.Clock.Advance(time.Minute)
	if got := message(); got != "inbox 3 d, slow after 2 d (default threshold)" {
		t.Errorf("within the refresh: %q; want the kept samples", got)
	}
	h.Clock.Advance(ops.AgingRefresh)
	if got := message(); got != "" {
		t.Errorf("after the refresh: %q; want no flag (slow after twice 3 d)", got)
	}
	h.Clock.Advance(72 * time.Hour)
	if got := message(); got != "inbox 6 d, slow after 6 d" {
		t.Errorf("past the adaptive line: %q", got)
	}
}
