package domain

import (
	"encoding/json"
	"regexp"
	"strings"
)

// OpAttemptRecordUsage is attempt.record_usage (02#16.2): what an attempt cost, with the finish or later.
const OpAttemptRecordUsage = "attempt.record_usage"

// Usage is an attempt's usage (02#10.3): every figure nullable, and a figure not known stays null,
// never zero (C-19 criterion 1). CostUSD is a plain decimal in text (04: decimals are strings).
type Usage struct {
	InputTokens      *int64
	OutputTokens     *int64
	CacheReadTokens  *int64
	CacheWriteTokens *int64
	CostUSD          *string
	ToolCalls        *int64
	Turns            *int64
	ActiveSeconds    *int64
	// Detail is anything else the agent kind reports: a JSON object, nil for none.
	Detail json.RawMessage
}

// The names of the usage's fields, as the wire and the events carry them.
const (
	FieldInputTokens      = "input_tokens"
	FieldOutputTokens     = "output_tokens"
	FieldCacheReadTokens  = "cache_read_tokens"
	FieldCacheWriteTokens = "cache_write_tokens" //nolint:gosec // G101: a field name that mentions tokens, not a credential
	FieldCostUSD          = "cost_usd"
	FieldToolCalls        = "tool_calls"
	FieldTurns            = "turns"
	FieldActiveSeconds    = "active_seconds"
	FieldUsageDetail      = "usage_detail"
)

// UsageCountNames are the whole-number figures in the order the docs list them.
var UsageCountNames = []string{ //nolint:gochecknoglobals // a read-only list
	FieldInputTokens, FieldOutputTokens, FieldCacheReadTokens, FieldCacheWriteTokens, FieldToolCalls, FieldTurns, FieldActiveSeconds,
}

// UsageCounts are the whole-number figures, by name, as pointers into u.
func (u *Usage) UsageCounts() map[string]**int64 {
	return map[string]**int64{
		FieldInputTokens: &u.InputTokens, FieldOutputTokens: &u.OutputTokens, FieldCacheReadTokens: &u.CacheReadTokens,
		FieldCacheWriteTokens: &u.CacheWriteTokens, FieldToolCalls: &u.ToolCalls, FieldTurns: &u.Turns,
		FieldActiveSeconds: &u.ActiveSeconds,
	}
}

// Empty says whether no figure is given.
func (u *Usage) Empty() bool {
	return u.CostUSD == nil && len(u.Detail) == 0 && countsEmpty(u)
}

func countsEmpty(u *Usage) bool {
	for _, p := range u.UsageCounts() {
		if *p != nil {
			return false
		}
	}
	return true
}

var decimalRule = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,6})?$`)

// CanonicalCost is a cost as the store keeps it, so every store reads back what was written: no
// trailing zeros after the point ("0.4120" is "0.412", "5.0" is "5").
func CanonicalCost(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// CheckUsage is the pure validation of the figures sent (C-19 criterion 2): none negative (the
// wire reader refuses what is not a number), cost a plain decimal, the detail a JSON object, and at
// least one figure.
func CheckUsage(u Usage) error {
	var p problems
	counts := u.UsageCounts()
	for _, name := range UsageCountNames {
		if v := *counts[name]; v != nil && *v < 0 {
			p.add(name, bad(FieldOutOfRange, "must not be negative"))
		}
	}
	if u.CostUSD != nil && !decimalRule.MatchString(*u.CostUSD) {
		p.add(FieldCostUSD, bad(FieldOutOfRange, "must be a plain decimal of 0 or more with at most 6 places, such as \"0.4120\""))
	}
	if len(u.Detail) > 0 {
		var obj map[string]json.RawMessage
		if json.Unmarshal(u.Detail, &obj) != nil || obj == nil {
			p.add(FieldUsageDetail, bad(FieldWrongType, "must be a JSON object"))
		} else if len(u.Detail) > CustomMax {
			p.add(FieldUsageDetail, tooLong(CustomMax, "must be at most %d bytes"))
		} else if i := checkNumbers(u.Detail); i.text != "" {
			p.add(FieldUsageDetail, i)
		}
	}
	if len(p) == 0 && u.Empty() {
		p.add("usage", bad(FieldRequired, "names no figure: send at least one of the usage fields (02#10.3)"))
	}
	return p.refusal("usage")
}

// Record sets the figures named in in over u, and reports whether anything changed: a figure not
// named stays as it was, one named again is replaced (the event keeps the old one), and the same
// figures twice change nothing (E-2).
func (u *Usage) Record(in Usage) bool {
	changed := false
	counts := u.UsageCounts()
	for name, p := range in.UsageCounts() {
		if *p == nil {
			continue
		}
		if cur := *counts[name]; cur == nil || *cur != **p {
			*counts[name], changed = new(**p), true
		}
	}
	if in.CostUSD != nil {
		cost := CanonicalCost(*in.CostUSD)
		if u.CostUSD == nil || *u.CostUSD != cost {
			u.CostUSD, changed = &cost, true
		}
	}
	if len(in.Detail) > 0 {
		if canon := canonicalJSON(in.Detail); string(canon) != string(canonicalJSON(u.Detail)) {
			u.Detail, changed = canon, true
		}
	}
	return changed
}

// canonicalJSON is raw as compact JSON with its keys in order, so two spellings of one object compare equal.
func canonicalJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	b, _ := json.Marshal(v) //nolint:errchkjson // a value just decoded encodes
	return b
}

// UsageChanges is what the event of recorded usage carries (E-1): the figures that differ, the old
// one beside the new.
func UsageChanges(before, after *Attempt) []Change {
	values := func(a *Attempt) row {
		r := row{names: []string{
			FieldInputTokens, FieldOutputTokens, FieldCacheReadTokens, FieldCacheWriteTokens, FieldCostUSD, FieldToolCalls,
			FieldTurns, FieldActiveSeconds, FieldUsageDetail,
		}, values: map[string]any{FieldCostUSD: optional(a.CostUSD)}}
		for name, p := range a.UsageCounts() {
			r.values[name] = optional(*p)
		}
		r.values[FieldUsageDetail] = nil
		if len(a.Detail) > 0 {
			r.values[FieldUsageDetail] = a.Detail
		}
		return r
	}
	was := values(before)
	return rowChanges(&was, values(after))
}
