package transport_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestLinkJSONNamesBothTasksByKeyAndID(t *testing.T) {
	l := domain.Link{
		ID: uuid.New(), From: uuid.New(), To: uuid.New(), Kind: domain.LinkDependsOn, CreatedBy: domain.OwnerActorID(),
		CreatedAt: time.Date(2026, 12, 13, 1, 2, 3, 4000, time.UTC),
	}
	got := transport.LinkJSON(l, domain.Task{Key: "ERG-1"}, domain.Task{Key: "ERG-2"})
	if got["from_task"] != "ERG-1" || got["to_task"] != "ERG-2" || got["from_task_id"] != l.From.String() || got["note"] != nil ||
		got["created_at"] != "2026-12-13T01:02:03.000004Z" || got["kind"] != "depends_on" {
		t.Errorf("%v", got)
	}
}

func TestDecodeLinkAddRefusesWhatItCannotRead(t *testing.T) {
	in, reason, err := transport.DecodeLinkAdd(map[string]any{"from": "ERG-1", "to": "ERG-2", "kind": "related_to", "note": nil, "reason": "same work"})
	if err != nil || in.From != "ERG-1" || in.To != "ERG-2" || in.Kind != "related_to" || in.Note != nil || *reason != "same work" {
		t.Fatalf("%+v %v %v", in, reason, err)
	}
	for field, body := range map[string]map[string]any{
		"weight": {"from": "ERG-1", "weight": 3},
		"from":   {"from": 7},
		"note":   {"note": []string{"x"}},
	} {
		_, _, err := transport.DecodeLinkAdd(body)
		if r, ok := domain.RefusalOf(err); !ok || r.Code != domain.CodeValidationFailed || r.Fields[0].Field != field {
			t.Errorf("%s: %v", field, err)
		}
	}
}
