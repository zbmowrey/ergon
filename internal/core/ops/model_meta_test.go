package ops_test

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The model's settings (TS-2, W2-15): the JSON value of each setting set, by key; a setting not
// here has its default.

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
