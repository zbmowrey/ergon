package transport_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestDecodeQueueClaimReadsEveryMember(t *testing.T) {
	in, format, err := transport.DecodeQueueClaim(map[string]any{
		"lane": "opus", "include_accepted": true, "task": "ERG-1", "holder": "agent-2", "worker_label": "alpha",
		"session_ref": "s", "model": "m", "max_bytes": float64(4096), "format": "brief", "reason": "why",
	})
	if err != nil || *in.Lane != "opus" || !in.IncludeAccepted || *in.Task != "ERG-1" || *in.Holder != "agent-2" || in.MaxBytes != 4096 ||
		format != transport.FormatBrief || *in.Reason != "why" {
		t.Fatalf("%+v %q %v", in, format, err)
	}
	for field, body := range map[string]map[string]any{
		"include_accepted": {"include_accepted": "yes"}, "max_bytes": {"max_bytes": 1.5}, "format": {"format": "xml"},
		"lane": {"lane": 1}, "colour": {"colour": "red"},
	} {
		_, _, err := transport.DecodeQueueClaim(body)
		if r, ok := domain.RefusalOf(err); !ok || len(r.Fields) != 1 || r.Fields[0].Field != field {
			t.Errorf("%v: %v; want the problem on %s", body, err, field)
		}
	}
}

func TestDecodeAttemptCallTakesItsOwnMembers(t *testing.T) {
	in, err := transport.DecodeAttemptCall(ops.OpAttemptHeartbeat, "a", map[string]any{"progress_note": "half", "reason": "r"})
	if err != nil || in.Attempt != "a" || *in.ProgressNote != "half" || *in.Reason != "r" {
		t.Fatalf("%+v %v", in, err)
	}
	for field, body := range map[string]map[string]any{"model": {"model": 1}, "progress_note": {"progress_note": "x"}} {
		_, err := transport.DecodeAttemptCall(ops.OpAttemptStart, "a", body)
		if r, ok := domain.RefusalOf(err); !ok || len(r.Fields) != 1 || r.Fields[0].Field != field {
			t.Errorf("%v: %v; want the problem on %s", body, err, field)
		}
	}
	if _, err := transport.DecodeAttemptRelease("a", map[string]any{"force": "yes", "reason": 2}); err == nil {
		t.Error("a release with a wrong force and reason was read")
	}
}

func TestParseQueuePeekReadsTheQuery(t *testing.T) {
	query := func(q map[string]string) func(string) string { return func(k string) string { return q[k] } }
	in, perr := transport.ParseQueuePeek(query(map[string]string{"lane": "opus", "include_accepted": "true", "limit": "3"}))
	if perr != nil || *in.Lane != "opus" || !in.IncludeAccepted || in.Limit != 3 {
		t.Fatalf("%+v %v", in, perr)
	}
	for name, q := range map[string]map[string]string{"include_accepted": {"include_accepted": "yes"}, "limit": {"limit": "x"}} {
		if _, perr := transport.ParseQueuePeek(query(q)); perr == nil || perr.Name != name {
			t.Errorf("%v: %v; want the problem on %s", q, perr, name)
		}
	}
}

func TestClaimJSONSaysWhatWaitsOrWhatWasClaimed(t *testing.T) {
	none := transport.ClaimJSON(ops.ClaimAnswer{Waiting: map[string]int{"dependency": 2}}, "", domain.SurfaceAPI)
	if waiting, _ := none["waiting"].(map[string]any); none["claimed"] != false || waiting["dependency"] != 2 {
		t.Errorf("nothing claimed: %v", none)
	}
	claimed := ops.ClaimAnswer{Claimed: true, Attempt: &ops.AttemptView{}, Task: &domain.Task{}, Lease: &ops.LeaseTerms{}}
	if got := transport.ClaimJSON(claimed, "", domain.SurfaceAPI); got["bundle"] != nil || got["brief"] != nil {
		t.Errorf("no bundle read: %v", got)
	}
	claimed.Bundle = &ops.BundleRead{}
	if got := transport.ClaimJSON(claimed, transport.FormatBrief, domain.SurfaceMCP); got["brief"] == nil || got["bundle"] != nil {
		t.Errorf("format brief: %v", got)
	}
}
