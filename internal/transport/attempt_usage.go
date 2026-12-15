package transport

import (
	"encoding/json"
	"math"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// usageTakes says attempt.record_usage's members in an unknown-member problem.
const usageTakes = ops.OpAttemptRecordUsage +
	" takes input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, cost_usd, tool_calls, turns, active_seconds, usage_detail and reason"

// DecodeAttemptRecordUsage reads attempt.record_usage's arguments beside the attempt (04#6.1), the
// same on REST and MCP: the counts as whole numbers (a negative one is the core's refusal, a text or
// a fraction is wrong_type), cost_usd as a decimal in a string (04: decimals are strings), usage_detail as an
// object. A figure sent as null was not sent.
func DecodeAttemptRecordUsage(attempt string, body map[string]any) (ops.AttemptUsage, error) {
	in := ops.AttemptUsage{Attempt: attempt}
	counts := in.UsageCounts()
	var bad []domain.FieldProblem
	for name, v := range body {
		if v == nil {
			continue
		}
		p, isCount := counts[name]
		var problem string
		switch {
		case isCount:
			problem = usageCount(v, p)
		case name == domain.FieldCostUSD:
			problem = usageText(v, &in.CostUSD, "must be a decimal in a string, such as \"0.4120\"")
		case name == fieldReason:
			problem = usageText(v, &in.Reason, mustBeString)
		case name == domain.FieldUsageDetail:
			problem = usageDetail(v, &in.Detail)
		default:
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: usageTakes})
			continue
		}
		if problem != "" {
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: problem})
		}
	}
	return in, refusal(bad)
}

// usageCount reads a whole number into p; it answers what is wrong when v is not one.
func usageCount(v any, p **int64) string {
	n, ok := v.(float64)
	if !ok || n != math.Trunc(n) || math.Abs(n) > 1<<53 {
		return mustBeWhole
	}
	*p = new(int64(n))
	return ""
}

func usageText(v any, into **string, problem string) string {
	s, ok := v.(string)
	if !ok {
		return problem
	}
	*into = &s
	return ""
}

func usageDetail(v any, into *json.RawMessage) string {
	obj, ok := v.(map[string]any)
	if !ok {
		return "must be an object"
	}
	*into, _ = json.Marshal(obj) //nolint:errchkjson // a decoded object encodes
	return ""
}

// usageJSON is an attempt's usage (02#10.3) as the wire carries it: each figure null until it is
// recorded, the cost a decimal string.
func usageJSON(u domain.Usage) map[string]any {
	out := map[string]any{domain.FieldCostUSD: orNil(u.CostUSD), domain.FieldUsageDetail: nil}
	for name, p := range u.UsageCounts() {
		out[name] = orNil(*p)
	}
	if len(u.Detail) > 0 {
		out[domain.FieldUsageDetail] = json.RawMessage(u.Detail)
	}
	return out
}
