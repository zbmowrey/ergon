package harness_test

import (
	"testing"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// fileRef files a task carrying external_ref ref under key, over the surface.
func fileRef(t *testing.T, s surface, title, ref, key string) outcome {
	t.Helper()
	c := call{
		op: ops.OpTaskCreate, method: "POST", path: "/tasks", key: key,
		body: `{"title":"` + title + `","external_ref":"` + ref + `"}`,
		args: map[string]any{"title": title, "external_ref": ref},
	}
	return s.do(t, agentToken, c)
}

// S-27 criterion 1 on both surfaces: a filing replayed after its idempotency key has expired
// (24 hours; the test clock moves past it) is refused as a duplicate on its external_ref.
func TestS27_AC1_AFilingReplayedAfterItsKeyExpiredIsRefusedAsADuplicate(t *testing.T) {
	for _, mk := range []func(*testing.T) surface{restSurface, mcpSurface} {
		s := mk(t)
		t.Run(string(s.name), func(t *testing.T) {
			if got := fileRef(t, s, "S27 first", "producer-1", "s27-key"); !got.Accepted {
				t.Fatalf("the first filing: %+v", got)
			}
			s.h.Clock.Advance(ops.IdempotencyRetention + time.Hour)
			got := fileRef(t, s, "S27 first", "producer-1", "s27-key")
			if got.Accepted || got.Code != string(domain.CodeDuplicate) {
				t.Fatalf("the replay after the key expired: %+v, want a %s refusal", got, domain.CodeDuplicate)
			}
			if len(got.Fields) != 1 || got.Fields[0] != "external_ref:"+string(domain.FieldTaken) {
				t.Errorf("the refusal names %v, want external_ref taken", got.Fields)
			}
		})
	}
}

// S-27 criterion 2 on both surfaces: two filings with different references are both created.
func TestS27_AC2_TwoFilingsWithDifferentReferencesAreBothCreated(t *testing.T) {
	for _, mk := range []func(*testing.T) surface{restSurface, mcpSurface} {
		s := mk(t)
		t.Run(string(s.name), func(t *testing.T) {
			if got := fileRef(t, s, "S27 a", "producer-a", "s27-a"); !got.Accepted {
				t.Fatalf("first: %+v", got)
			}
			s.h.Clock.Advance(ops.IdempotencyRetention + time.Hour)
			if got := fileRef(t, s, "S27 b", "producer-b", "s27-b"); !got.Accepted {
				t.Fatalf("second, different reference: %+v", got)
			}
		})
	}
}
