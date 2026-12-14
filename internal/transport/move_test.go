package transport_test

import (
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestDecodeTaskMove(t *testing.T) {
	raw := map[string]json.RawMessage{"after": json.RawMessage(`"ERG-2"`), "expected_version": json.RawMessage("3"), "reason": json.RawMessage(`"first"`)}
	in, err := transport.DecodeTaskMove("ERG-1", raw)
	if err != nil || in.Task != "ERG-1" || *in.Move.After != "ERG-2" || *in.ExpectedVersion != 3 || *in.Reason != "first" || in.Move.Before != nil {
		t.Errorf("DecodeTaskMove = %+v, %v", in, err)
	}
	raw = map[string]json.RawMessage{"top": json.RawMessage("1"), "expected_version": json.RawMessage("1.5"), "where": json.RawMessage("null")}
	_, err = transport.DecodeTaskMove("ERG-1", raw)
	r, ok := domain.RefusalOf(err)
	if !ok || len(r.Fields) != 3 || r.Fields[0].Field != "expected_version" || r.Fields[1].Field != "top" || r.Fields[2].Code != domain.FieldUnknown {
		t.Errorf("bad members: %+v", r)
	}
}
