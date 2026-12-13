package ops_test

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The model's settings (TS-2, W2-15): the JSON value of each setting set, by key; a setting not
// here has its default.

var settingKeys = []string{"lease.seconds", "lease.seconds", "flow.aging.mode", "no.such.setting"}

func (m *model) settingSet(rt *rapid.T) {
	c := setupCaller(rt)
	in := ops.SettingSetInput{
		Key:   rapid.SampledFrom(settingKeys).Draw(rt, "key"),
		Value: json.RawMessage(rapid.SampledFrom([]string{"900", "1800", `"fixed"`, `"adaptive"`, "0", `"x"`}).Draw(rt, "value")),
	}
	before := m.written()
	got, err := m.h.SetSetting(context.Background(), c, in)
	code := m.admits(rt, c, domain.CapAdmin)
	if code == "" {
		_, refusal := domain.CheckSetting(in.Key, in.Value)
		code = codeOf(refusal)
	}
	switch {
	case code != "":
		refusedWith(rt, "setting.set", err, code)
		m.nothingWritten(rt, before, "a refused setting.set")
	case err != nil || string(got.Value) != string(in.Value) || got.UpdatedAt == nil:
		rt.Fatalf("setting.set answered %+v (error %v); want %s", got, err, in.Value)
	case m.settings[in.Key] == string(in.Value):
		m.nothingWritten(rt, before, "a setting.set to the value it holds")
	default:
		m.oneEvent(rt, before, ops.OpSettingSet, domain.EntitySetting)
		if m.settings == nil {
			m.settings = map[string]string{}
		}
		m.settings[in.Key] = string(in.Value)
	}
}

func (m *model) metaDescribe(rt *rapid.T) {
	c := caller(rt)
	before := m.written()
	got, err := m.h.DescribeMeta(context.Background(), c)
	m.nothingWritten(rt, before, "meta.describe")
	if c.ActorID == uuid.Nil {
		refusedWith(rt, "meta.describe", err, domain.CodeForbidden)
		return
	}
	if err != nil || len(got.Settings) != len(domain.Settings()) || len(got.Limits) != len(domain.Limits()) ||
		len(got.Fields) != len(domain.TaskFields()) || len(got.Enums) != len(domain.Enums()) {
		rt.Fatalf("meta.describe: %d settings, %d limits, %d fields, %d enums (error %v)", len(got.Settings), len(got.Limits), len(got.Fields), len(got.Enums), err)
	}
	for _, s := range got.Settings {
		want, set := m.settings[s.Key]
		if !set {
			b, err := json.Marshal(s.Default)
			if err != nil {
				rt.Fatal(err)
			}
			want = string(b)
		}
		if string(s.Value) != want || (s.UpdatedAt != nil) != set {
			rt.Fatalf("meta.describe: setting %s is %s (updated_at %v); want %s", s.Key, s.Value, s.UpdatedAt, want)
		}
	}
}
