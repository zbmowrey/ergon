package ops_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// W6-11 (O-13 criterion 1, E6.4 second half): a threshold set in the settings moves the markers at
// the next read, which every view makes within one refresh; setting it back clears them.
func TestO13_AC1_AChangedThresholdMovesTheMarkersAtTheNextRead(t *testing.T) {
	r := newQueueRig(t)
	held := r.ready("held", "opus", domain.PriorityNormal)
	r.claim(r.one, ops.QueueClaim{Lane: new("opus")})
	r.h.Clock.Advance(6 * time.Minute)
	attention := func() domain.Attention {
		t.Helper()
		got, err := r.h.GetTaskWith(r.ctx, ownerOnUI, held.Key, nil)
		if err != nil {
			t.Fatal(err)
		}
		return got.Flags.Attention
	}
	set := func(v string) {
		t.Helper()
		if _, err := r.h.SetSetting(r.ctx, ownerOnUI, ops.SettingSetInput{Key: "lease.late_after_seconds", Value: json.RawMessage(v)}); err != nil {
			t.Fatal(err)
		}
	}
	if got := attention(); got == domain.AttentionStuck {
		t.Fatalf("6 min after the claim with the 10-minute limit: %s; want not stuck", got)
	}
	set("300")
	if got := attention(); got != domain.AttentionStuck {
		t.Errorf("after lowering the heartbeat limit to 5 min: %s; want stuck", got)
	}
	set("600")
	if got := attention(); got == domain.AttentionStuck {
		t.Errorf("after setting it back to 10 min: %s; want not stuck", got)
	}
}
