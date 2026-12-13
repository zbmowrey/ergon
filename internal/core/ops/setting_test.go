package ops_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
)

// brokenSettings is a settings store whose method named fail fails.
type brokenSettings struct {
	ops.SettingStore
	fail string
}

func (b brokenSettings) Settings(ctx context.Context) ([]ops.StoredSetting, error) {
	if b.fail == "Settings" {
		return nil, errBroken
	}
	return b.SettingStore.Settings(ctx)
}

func (b brokenSettings) PutSetting(ctx context.Context, key string, value json.RawMessage, at time.Time) error {
	if b.fail == "PutSetting" {
		return errBroken
	}
	return b.SettingStore.PutSetting(ctx, key, value, at)
}

var ownerAPI = domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceAPI, RequestID: "r"}

func TestSetSettingRecordsTheValueItReplaces(t *testing.T) {
	h := harness.NewCore(t)
	for _, v := range []string{"900", "1200"} {
		if _, err := h.SetSetting(context.Background(), ownerAPI, ops.SettingSetInput{Key: "lease.seconds", Value: json.RawMessage(v)}); err != nil {
			t.Fatal(err)
		}
	}
	events, err := h.Store.Events(context.Background(), ops.EventQuery{Through: 10, Limit: 10})
	if err != nil || len(events) != 2 || string(events[1].Changes[0].Before) != "900" || string(events[1].Changes[0].After) != "1200" {
		t.Errorf("events %+v (%v)", events, err)
	}
}

func TestSetSettingFailsWithTheStore(t *testing.T) {
	for _, fail := range []string{"Settings", "PutSetting"} {
		h := harness.NewCore(t, func(p *ops.Ports) { p.Settings = brokenSettings{p.Settings, fail} })
		_, err := h.SetSetting(context.Background(), ownerAPI, ops.SettingSetInput{Key: "lease.seconds", Value: json.RawMessage("60")})
		if !errors.Is(err, errBroken) {
			t.Errorf("%s failing: %v", fail, err)
		}
		if _, err := h.DescribeMeta(context.Background(), ownerAPI); fail == "Settings" && !errors.Is(err, errBroken) {
			t.Errorf("meta.describe with Settings failing: %v", err)
		}
	}
}
