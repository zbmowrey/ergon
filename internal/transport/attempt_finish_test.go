package transport_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestDecodeAttemptFinishReadsEveryMember(t *testing.T) {
	in, err := transport.DecodeAttemptFinish("a", map[string]any{
		"outcome": "blocked", "summary": "s", "changed": []any{map[string]any{"repo": "r", "path": "p", "note": "n"}},
		"commits": []any{}, "verified": "v", "findings": []any{"f"}, "next": "x", "result_raw": "raw", "blocked_on": "b", "reason": "why",
	})
	if err != nil || in.Attempt != "a" || *in.Outcome != "blocked" || in.Changed[0].Path != "p" || *in.Changed[0].Repo != "r" ||
		in.Commits == nil || len(in.Commits) != 0 || in.Findings[0] != "f" || *in.BlockedOn != "b" || *in.Reason != "why" || *in.ResultRaw != "raw" {
		t.Fatalf("%+v %v", in, err)
	}
	if in, err := transport.DecodeAttemptFinish("a", map[string]any{"summary": "s", "changed": nil}); err != nil || in.Changed != nil || in.Commits != nil {
		t.Errorf("a list left out or null is not reported: %+v %v", in, err)
	}
}

func TestDecodeAttemptFinishNamesTheMemberOfTheWrongType(t *testing.T) {
	for field, body := range map[string]map[string]any{
		"changed": {"changed": "parse.go"}, "commits": {"commits": []any{map[string]any{"hash": "abc"}}}, "findings": {"findings": []any{1}},
		"summary": {"summary": 1}, "colour": {"colour": "red"},
	} {
		_, err := transport.DecodeAttemptFinish("a", body)
		if r, ok := domain.RefusalOf(err); !ok || len(r.Fields) != 1 || r.Fields[0].Field != field {
			t.Errorf("%v: %v; want the problem on %s", body, err, field)
		}
	}
}
