package transport_test

import (
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestDecodeTaskDropRefusesWhatItCannotRead(t *testing.T) {
	in, err := transport.DecodeTaskDrop("ERG-1", map[string]any{"resolution": "duplicate", "other_task": "ERG-2", "reason": "filed twice"})
	if err != nil || in.Task != "ERG-1" || in.Drop.Resolution != domain.ResolutionDuplicate || *in.Drop.OtherTask != "ERG-2" || *in.Reason != "filed twice" {
		t.Fatalf("%+v %v", in, err)
	}
	if in, err = transport.DecodeTaskDrop("ERG-1", map[string]any{"resolution": "obsolete", "other_task": nil}); err != nil || in.Drop.OtherTask != nil {
		t.Errorf("a null other_task: %+v %v", in, err)
	}
	if in, err = transport.DecodeTaskDrop("ERG-1", map[string]any{"cascade": true}); err != nil || !in.Cascade || in.Force {
		t.Errorf("cascade: %+v %v", in, err)
	}
	for field, body := range map[string]map[string]any{
		"cascade": {"cascade": "yes"}, "children": {"children": true}, "resolution": {"resolution": 7}, "reason": {"reason": []any{}},
	} {
		_, err := transport.DecodeTaskDrop("ERG-1", body)
		if r, ok := domain.RefusalOf(err); !ok || len(r.Fields) != 1 || r.Fields[0].Field != field {
			t.Errorf("%v: %v; want the problem on %s", body, err, field)
		}
	}
}
