package transport_test

import (
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

func decodeBatch(t *testing.T, body string) (ops.TaskBatch, error) {
	t.Helper()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatal(err)
	}
	return transport.DecodeTaskBatch(raw)
}

func TestDecodeTaskBatchReadsItemsAndTheirOwnMembers(t *testing.T) {
	in, err := decodeBatch(t, `{"reason":"plan","items":[{"local_name":"a","title":"A","priority":"high"},{"local_name":"b","title":"B","parent":"@a","links":[{"kind":"depends_on","to":"@a","note":"n"}]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	b := in.Items[1]
	if *in.Reason != "plan" || len(in.Items) != 2 || in.Items[0].Fields["priority"] != "high" || *b.Parent != "@a" || b.Links[0].To != "@a" || *b.Links[0].Note != "n" {
		t.Errorf("decoded %+v", in)
	}
	if _, ok := b.Fields["parent"]; ok {
		t.Error("parent was left among the fields")
	}
}

func TestDecodeTaskBatchNamesWhatItCannotRead(t *testing.T) {
	_, err := decodeBatch(t, `{"reason":1,"extra":true,"items":[{"local_name":2,"parent":3,"links":"x","priority":4}]}`)
	r, ok := domain.RefusalOf(err)
	if !ok {
		t.Fatalf("want a refusal, got %v", err)
	}
	got := map[string]domain.FieldCode{}
	for _, f := range r.Fields {
		got[f.Field] = f.Code
	}
	for field, code := range map[string]domain.FieldCode{
		"reason": domain.FieldWrongType, "extra": domain.FieldUnknown, "items/0/local_name": domain.FieldWrongType,
		"items/0/parent": domain.FieldWrongType, "items/0/links": domain.FieldWrongType, "items/0/priority": domain.FieldWrongType,
	} {
		if got[field] != code {
			t.Errorf("%s: %q, want %q (all %v)", field, got[field], code, got)
		}
	}
	if _, err := decodeBatch(t, `{"items":{}}`); err == nil {
		t.Error("items that are not a list were read")
	}
}

func FuzzDecodeTaskBatch(f *testing.F) {
	f.Add(`{"items":[{"local_name":"a","title":"A","links":[{"kind":"depends_on","to":"@b"}]},{"local_name":"b","title":"B","parent":"@a"}]}`)
	f.Add(`{"items":[{"due_at":"2026-12-20"}],"reason":null}`)
	f.Fuzz(func(t *testing.T, body string) {
		var raw map[string]json.RawMessage
		if json.Unmarshal([]byte(body), &raw) != nil {
			return
		}
		in, err := transport.DecodeTaskBatch(raw)
		if err != nil {
			if _, ok := domain.RefusalOf(err); !ok {
				t.Fatalf("not a refusal: %v", err)
			}
			return
		}
		_ = domain.CheckBatch(in.Items, domain.WriterProducer) // never panics
	})
}
