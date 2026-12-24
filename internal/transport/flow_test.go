package transport_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/domain/flow"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// W6-04c: flow.summary's query is read by name, lists as "any of", and a bad one names its argument.
func TestParseFlowSummaryReadsTheQuery(t *testing.T) {
	a, perr := transport.ParseFlowSummary(map[string][]string{
		"status": {"ready,claimed"}, "lane": {"opus"}, "project": {"ergon"}, "priority": {"high"}, "limit": {"3"}, "days": {"7"}, "from": {"2026-12-01"},
	})
	in, qerr := transport.FlowQueryOf(a)
	if perr != nil || qerr != nil || len(in.Filter.Statuses) != 2 || in.Filter.Lanes[0] != "opus" || in.Filter.Projects[0] != "ergon" ||
		in.Filter.Priorities[0] != domain.PriorityHigh || in.Attention != 3 || in.Days != 7 || in.From.Day() != 1 {
		t.Fatalf("%+v %v %v", in, perr, qerr)
	}
}

func TestFlowSummaryNamesABadArgument(t *testing.T) {
	for name, q := range map[string]map[string][]string{
		"sort": {"sort": {"order"}}, "limit": {"limit": {"x"}}, "days": {"days": {"week"}},
	} {
		if _, perr := transport.ParseFlowSummary(q); perr == nil || perr.Name != name {
			t.Errorf("%v: %v; want %s named", q, perr, name)
		}
	}
	for name, a := range map[string]transport.FlowArgs{"status": {Status: []string{"lost"}}, "from": {From: "yesterday"}} {
		if _, perr := transport.FlowQueryOf(a); perr == nil || perr.Name != name {
			t.Errorf("%+v: %v; want %s named", a, perr, name)
		}
	}
}

// The period's numbers go out as counts, a stat too few for a number as null (O-20 criterion 4).
func TestFlowJSONGivesThePeriodAsCounts(t *testing.T) {
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	s := ops.FlowSummary{
		Attention:   []ops.FlowRow{{Task: domain.Task{Key: "ERG-1", Title: "waits", Status: domain.StatusInbox}}},
		Aging:       map[domain.Status]domain.Aging{domain.StatusInbox: {Slow: time.Hour, Stuck: 2 * time.Hour, DefaultSlow: true}},
		PeriodFirst: first,
		Period: &flow.Summary{
			Days: []flow.Day{{Done: []string{"A"}, WIP: []string{"B", "C"}}}, Done: []string{"A"},
			Lead: flow.Stat{N: 5, Median: time.Hour, P85: 2 * time.Hour}, Cycle: flow.Stat{N: 2, TooFew: true},
			TimeInStatus: map[domain.Status]flow.Stat{domain.StatusReady: {N: 1, TooFew: true}},
		},
	}
	got := transport.FlowJSON(s)
	p, _ := got["period"].(map[string]any)
	lead, _ := p["lead"].(map[string]any)
	cycle, _ := p["cycle"].(map[string]any)
	wip, _ := p["wip_per_day"].([]int)
	th, _ := got["thresholds"].(map[string]any)
	inbox, _ := th["inbox"].(map[string]any)
	if p["first_day"] != "2026-12-01" || p["done"] != 1 || lead["median_seconds"] != int64(3600) || cycle["median_seconds"] != nil ||
		len(wip) != 1 || wip[0] != 2 || inbox["slow_seconds"] != int64(3600) || inbox["default_slow"] != true {
		t.Fatalf("%+v", got)
	}
	rows, _ := got[transport.KeyAttention].([]map[string]any)
	if len(rows) != 1 || rows[0]["key"] != "ERG-1" || rows[0]["title"] != "waits" || rows[0]["status"] != "inbox" || rows[0]["lane"] != nil {
		t.Fatalf("attention %+v", rows)
	}
}
