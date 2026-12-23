package domain_test

import (
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// The enums of docs/02-domain-model.md section 5, typed from the doc.
func docEnums() map[string]string {
	return map[string]string{
		"status":           "inbox ready claimed in_progress needs_owner blocked in_review done dropped",
		"status_reason":    "unreadied approval_declined reopened released lease_expired changes_requested unblocked answered approved revived question approval manual no_response attempt_blocked attempt_partial attempt_failed attempts_exhausted",
		"resolution":       "completed wont_do duplicate superseded obsolete",
		"task_type":        "task bug research chore decision group",
		"priority":         "urgent high normal low",
		"risk":             "low medium high",
		"reasoning_effort": "low medium high xhigh max",
		"source_kind":      "conversation agent_session schedule dashboard import api",
		"actor_kind":       "human agent system",
		"capability":       "read produce consume dispatch relay admin report",
		"link_kind":        "depends_on duplicate_of supersedes follow_up_of related_to",
		"comment_kind":     "note decision tried failed worked learned next",
		"attachment_kind":  "file link path commit pull_request knowledge",
		"attachment_role":  "context evidence other",
		"attempt_state":    "claimed running waiting ended",
		"attempt_outcome":  "done partial blocked failed released expired cancelled",
		"question_state":   "open answered withdrawn",
		"surface":          "api mcp ui system",
		"entity":           "task comment attachment link attempt question actor lane tag setting view credential run",
		"run_state":        "running waiting succeeded failed cancelled lost",
	}
}

func TestEnumsAreThoseOfTheDomainModel(t *testing.T) {
	want := docEnums()
	got := domain.Enums()
	if len(got) != len(want) {
		t.Fatalf("Enums() has %d enums, the doc %d", len(got), len(want))
	}
	for _, e := range got {
		if w := want[e.Name]; joined(e.Values) != w {
			t.Errorf("enum %s = %q, the doc has %q", e.Name, joined(e.Values), w)
		}
		if named, ok := domain.EnumNamed(e.Name); !ok || !named.Has(e.Values[0]) || named.Has("") {
			t.Errorf("EnumNamed(%s) = %v, %v", e.Name, named, ok)
		}
	}
	if _, ok := domain.EnumNamed("colour"); ok {
		t.Error("EnumNamed found an enum the doc does not have")
	}
}

func TestOpenIsEveryStatusButTheClosedGroup(t *testing.T) {
	status, _ := domain.EnumNamed("status")
	for _, s := range status.Values {
		want := s != "done" && s != "dropped"
		if got := domain.Status(s).Open(); got != want {
			t.Errorf("%s.Open() = %v, want %v", s, got, want)
		}
	}
	for _, s := range []domain.Status{domain.StatusNew, "paused"} {
		if s.Open() {
			t.Errorf("%q.Open() = true for a value that is not a status", s)
		}
	}
}

func TestPriorityRankIsTheOrderOfTheList(t *testing.T) {
	for want, p := range []domain.Priority{"urgent", "high", "normal", "low"} {
		if got := p.Rank(); got != want {
			t.Errorf("%s.Rank() = %d, want %d", p, got, want)
		}
	}
	if got := domain.Priority("someday").Rank(); got != -1 {
		t.Errorf("Rank of a value that is not a priority = %d, want -1", got)
	}
}

func TestReasonsForEachStatus(t *testing.T) {
	cases := []struct {
		status  domain.Status
		reasons string
		nullOK  bool
	}{
		{"inbox", "unreadied approval_declined reopened unblocked approved answered", true},
		{"ready", "released lease_expired changes_requested unblocked answered approved reopened", true},
		{"claimed", "revived", true}, // T-10 revives to claimed (decision W4-01b)
		{"in_progress", "answered revived", true},
		{"needs_owner", "question approval", false},
		{"blocked", "manual no_response attempt_blocked attempt_partial attempt_failed attempts_exhausted", false},
		{"in_review", "", true},
		{"done", "", true},
		{"dropped", "", true},
		{domain.StatusNew, "", false},
		{"paused", "", false},
	}
	for _, c := range cases {
		reasons, nullOK := domain.ReasonsFor(c.status)
		if joined(reasons) != c.reasons || nullOK != c.nullOK {
			t.Errorf("ReasonsFor(%q) = %q, %v; want %q, %v", c.status, joined(reasons), nullOK, c.reasons, c.nullOK)
		}
	}
}

func TestCodesAreTheNamedRefusals(t *testing.T) {
	want := "validation_failed field_not_writable not_found forbidden version_conflict idempotency_conflict " +
		"invalid_transition not_ready not_eligible task_held attempt_ended actor_held evidence_required " +
		"open_children cycle duplicate question_closed limit_exceeded"
	if got := joined(domain.Codes()); got != want {
		t.Errorf("Codes() = %q, 16.4 has %q", got, want)
	}
}

func joined[T ~string](values []T) string {
	s := make([]string, len(values))
	for i, v := range values {
		s[i] = string(v)
	}
	return strings.Join(s, " ")
}
