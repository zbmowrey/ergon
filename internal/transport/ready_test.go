package transport_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestDecodeTaskDecideApprovalReadsTheOwnersDecision(t *testing.T) {
	in, behalf, err := transport.DecodeTaskDecideApproval("ERG-1", map[string]any{
		"decision": "declined", "note": "not now", "reason": "relayed", "on_behalf_of": domain.OwnerHandle,
	})
	if err != nil || in.Task != "ERG-1" || in.Decision != "declined" || *in.Note != "not now" || *in.Reason != "relayed" || behalf != domain.OwnerHandle {
		t.Fatalf("%+v %q %v", in, behalf, err)
	}
	for field, body := range map[string]map[string]any{"decision": {"decision": 1}, "note": {"note": false}, "force": {"force": true}} {
		_, _, err := transport.DecodeTaskDecideApproval("ERG-1", body)
		if r, ok := domain.RefusalOf(err); !ok || len(r.Fields) != 1 || r.Fields[0].Field != field {
			t.Errorf("%v: %v; want the problem on %s", body, err, field)
		}
	}
}
