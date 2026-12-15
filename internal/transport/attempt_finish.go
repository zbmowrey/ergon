package transport

import (
	"bytes"
	"encoding/json"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The members of a result that other shapes name too.
const (
	fieldChanged   = "changed"
	fieldCommits   = "commits"
	fieldNext      = "next"
	fieldBlockedOn = "blocked_on"
)

// finishTakes says attempt.finish's members in an unknown-member problem.
const finishTakes = ops.OpAttemptFinish + " takes outcome, summary, changed, commits, verified, findings, next, result_raw, blocked_on and reason"

// DecodeAttemptFinish reads attempt.finish's arguments beside the attempt (04#6.1), the same on REST
// (the body) and MCP: the texts by name; changed as {repo, path, note} items, commits as {repo, sha,
// url, title} items and findings as strings. A list sent as null or left out was not reported; []
// says none (08#7.2).
func DecodeAttemptFinish(attempt string, body map[string]any) (ops.AttemptFinish, error) {
	in := ops.AttemptFinish{Attempt: attempt}
	lists := map[string]any{fieldChanged: &in.Changed, fieldCommits: &in.Commits, fieldFindings: &in.Findings}
	var bad []domain.FieldProblem
	for name, into := range lists {
		v, given := body[name]
		delete(body, name)
		if !given || v == nil {
			continue
		}
		if !decodeList(v, into) {
			bad = append(bad, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: listShape(name)})
		}
	}
	texts := map[string]**string{
		fieldOutcome: &in.Outcome, fieldSummary: &in.Summary, fieldVerified: &in.Verified, fieldNext: &in.Next, "result_raw": &in.ResultRaw,
		fieldBlockedOn: &in.BlockedOn, fieldReason: &in.Reason,
	}
	if err := decodeTexts(finishTakes, body, texts); err != nil {
		r, _ := domain.RefusalOf(err)
		bad = append(bad, r.Fields...)
	}
	return in, refusal(bad)
}

// decodeList reads a list member into its typed list, refusing members its items do not have.
func decodeList(v, into any) bool {
	if _, isList := v.([]any); !isList {
		return false
	}
	b, err := json.Marshal(v)
	if err != nil {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(into) == nil
}

func listShape(name string) string {
	switch name {
	case fieldChanged:
		return "must be a list of {repo, path, note}, path required"
	case fieldCommits:
		return "must be a list of {repo, sha, url, title}, sha required"
	}
	return "must be a list of strings"
}

// resultJSON is an attempt's result fields (02#10.2) as AttemptView carries them: null until the
// finish, and a list null when it was not reported (a nil list marshals as null).
func resultJSON(r domain.Result) map[string]any {
	return map[string]any{
		fieldSummary: orNil(r.Summary), fieldChanged: r.Changed, fieldCommits: r.Commits, fieldVerified: orNil(r.Verified),
		fieldFindings: r.Findings, fieldNext: orNil(r.Next), "result_raw": orNil(r.ResultRaw),
	}
}
