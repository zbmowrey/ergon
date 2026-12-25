package rest_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// setting.set over REST: an admin changes a setting within its rule, audited by one event; the same
// value again changes nothing; a value outside the rule, an unknown key or a caller without admin
// is refused and nothing is written.
func TestSettingSetIsAuditedAndKeepsToTheRule(t *testing.T) {
	h := harness.NewCore(t)
	owner := api{t: t, h: rest.New(h.Core, transport.Config{Token: "t", Actor: domain.OwnerActorID()})}
	agent := api{t: t, h: rest.New(h.Core, cfg)}
	put := func(a api, key, body string) *reply {
		return a.do(http.MethodPut, "/api/v1/settings/"+key, "application/json", strings.NewReader(body))
	}
	res := put(owner, "lease.seconds", `{"value": 900, "reason": "shorter leases"}`)
	var s ops.SettingValue
	if err := json.Unmarshal(res.Body, &s); err != nil || res.StatusCode != http.StatusOK || string(s.Value) != "900" || s.UpdatedAt == nil {
		t.Fatalf("%d %s", res.StatusCode, res.Body)
	}
	events, _ := h.Store.Events(context.Background(), ops.EventQuery{Through: 1 << 40, Limit: 10})
	if len(events) != 1 || events[0].Action != "setting.set" || events[0].Entity != domain.EntitySetting ||
		events[0].EntityID != domain.SettingID("lease.seconds") || string(events[0].Changes[0].Before) != "null" || *events[0].Reason != "shorter leases" {
		t.Fatalf("events: %+v", events)
	}
	if res := put(owner, "lease.seconds", `{"value": 900}`); res.StatusCode != http.StatusOK {
		t.Errorf("the same value again: %d", res.StatusCode)
	}
	settingRefusals(t, func(as api, key, body string) *reply { return put(as, key, body) }, owner, agent)
	if after, _ := h.Store.HighWaterSeq(context.Background()); after != 1 {
		t.Errorf("%d events; the repeat and the refusals wrote some", after)
	}
}

// settingRefusals sends setting.set a value outside the rule, an unknown key and a caller without
// admin, and checks each refusal names what it should.
func settingRefusals(t *testing.T, put func(as api, key, body string) *reply, owner, agent api) {
	t.Helper()
	for _, value := range []string{"0", "86401", "9223372036854775807", "99999999999999999999"} {
		p := wantProblem(t, put(owner, "lease.seconds", `{"value": `+value+`}`), http.StatusUnprocessableEntity, "validation_failed")
		var code, field any
		if errs, _ := p["errors"].([]any); len(errs) == 1 {
			first, _ := errs[0].(map[string]any)
			code, field = first["code"], first["field"]
		}
		if code != "out_of_range" || field != "value" {
			t.Errorf("a lease of %s, outside the rule: %v", value, p["errors"])
		}
	}
	if p := wantProblem(t, put(owner, "no.such", `{"value": 1}`), http.StatusNotFound, "not_found"); p["entity"] != "setting" {
		t.Errorf("an unknown key: %v", p)
	}
	if p := wantProblem(t, put(agent, "lease.seconds", `{"value": 60}`), http.StatusForbidden, "forbidden"); p["capability"] != "admin" {
		t.Errorf("without admin: %v", p)
	}
}
