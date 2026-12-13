package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// OpSettingSet changes a setting (02#16.2): admin, on REST and the dashboard (MCP-16).
const OpSettingSet = "setting.set"

// SettingSetInput is what setting.set takes: the setting's key, its new JSON value and the reason.
type SettingSetInput struct {
	Key    string          `json:"key"`
	Value  json.RawMessage `json:"value"`
	Reason *string         `json:"reason,omitempty"`
}

// SetSetting gives a setting of 02#18 a new value, of its kind and within its rule, and answers
// the setting as meta.describe shows it. The value a setting already holds changes nothing and
// writes no event (E-2); limits are not settings and are refused as unknown keys.
func (c *Core) SetSetting(ctx context.Context, caller domain.Caller, in SettingSetInput) (SettingValue, error) {
	return write(ctx, c, caller, writeOp[SettingSetInput, SettingValue]{
		op: OpSettingSet, in: in,
		validate: func(in SettingSetInput) error {
			_, err := domain.CheckSetting(in.Key, in.Value)
			return errors.Join(err, domain.CheckReason(in.Reason))
		},
		body: func(ctx context.Context, in SettingSetInput, now time.Time) (SettingValue, []effect, error) {
			def, _ := domain.SettingNamed(in.Key)
			value, _ := domain.CheckSetting(in.Key, in.Value)
			set, err := c.storedSettings(ctx)
			if err != nil {
				return SettingValue{}, nil, err
			}
			cur, was := set[in.Key]
			if was && bytes.Equal(cur.Value, value) {
				return settingValue(def, set), nil, nil
			}
			var before json.RawMessage
			if was {
				before = cur.Value
			}
			stored := StoredSetting{Key: in.Key, Value: value, UpdatedAt: now}
			if err := c.ports.Settings.PutSetting(ctx, in.Key, value, now); err != nil {
				return SettingValue{}, nil, err
			}
			e := &domain.Event{
				Action: OpSettingSet, Entity: domain.EntitySetting, EntityID: domain.SettingID(in.Key),
				Changes: domain.SettingChanges(before, value), Reason: in.Reason,
			}
			return settingValue(def, map[string]StoredSetting{in.Key: stored}), []effect{{event: e}}, nil
		},
	})
}
