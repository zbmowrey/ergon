package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
)

// S-08 criterion 4 on REST: one read, GET /meta, returns every limit, the fields with theirs, and
// the settings with their values.
func TestS08_AC4_OneReadReturnsAllTheLimits(t *testing.T) {
	h := harness.NewCore(t)
	a := api{t: t, h: rest.New(h.Core, cfg)}
	if err := h.Store.PutSetting(context.Background(), "lease.seconds", json.RawMessage("900"), harness.Epoch); err != nil {
		t.Fatal(err)
	}
	res := a.do(http.MethodGet, "/api/v1/meta", "", nil)
	var m ops.Meta
	if err := json.Unmarshal(res.Body, &m); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	checkLimitsAndFields(t, m)
	got := map[string]ops.SettingValue{}
	for _, s := range m.Settings {
		got[s.Key] = s
	}
	if s := got["lease.seconds"]; string(s.Value) != "900" || s.UpdatedAt == nil || s.Default != float64(1800) {
		t.Errorf("a setting set: %+v", s)
	}
	if s := got["flow.aging.mode"]; string(s.Value) != `"adaptive"` || s.UpdatedAt != nil || len(s.Values) != 2 {
		t.Errorf("a setting at its default: %+v", s)
	}
	var raw struct {
		Settings []map[string]any `json:"settings"`
	}
	if err := json.Unmarshal(res.Body, &raw); err != nil || len(raw.Settings) == 0 || raw.Settings[0]["updated_at"] != nil {
		t.Errorf("updated_at of a default is not sent as null: %v", raw.Settings)
	}
}

func checkLimitsAndFields(t *testing.T, m ops.Meta) {
	t.Helper()
	for name, want := range map[string]int64{"title": 200, "tags_per_task": 30, "body": 2 << 20, "request_time": 30, "rate_reads": 600, "rate_writes": 300, "rate_uploads": 30} {
		if m.Limits[name].Value != want {
			t.Errorf("limit %s: %+v, want %d", name, m.Limits[name], want)
		}
	}
	if f := m.Fields["title"]; f.Max == nil || *f.Max != 200 || f.Null != "req" || len(f.Writers) == 0 {
		t.Errorf("field title: %+v", f)
	}
	if m.APIVersion != "v1" || len(m.Enums["status"]) != 9 {
		t.Errorf("api_version %q, status enum %v", m.APIVersion, m.Enums["status"])
	}
}
