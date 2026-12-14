package transport_test

import (
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestDecodeCommentAddReadsTheMembersAndNamesTheOthers(t *testing.T) {
	raw := map[string]json.RawMessage{
		"kind": json.RawMessage(`"tried"`), "body": json.RawMessage(`"words"`), "reply_to": json.RawMessage(`null`),
		"on_behalf_of": json.RawMessage(`"owner"`), "reason": json.RawMessage(`"why"`),
	}
	in, behalf, err := transport.DecodeCommentAdd("ERG-1", raw)
	if err != nil || behalf != "owner" || in.Task != "ERG-1" || *in.Comment.Kind != "tried" || *in.Comment.Body != "words" || in.Comment.ReplyTo != nil || *in.Reason != "why" {
		t.Fatalf("DecodeCommentAdd: %+v %q %v", in, behalf, err)
	}
	for member, want := range map[string]domain.Code{
		"author": domain.CodeFieldNotWritable, "attempt": domain.CodeValidationFailed, "nope": domain.CodeValidationFailed, "body": domain.CodeValidationFailed,
	} {
		_, _, err := transport.DecodeCommentAdd("ERG-1", map[string]json.RawMessage{member: json.RawMessage(`1`)})
		if r, ok := domain.RefusalOf(err); !ok || r.Code != want || r.Fields[0].Field != member {
			t.Errorf("%s: %v, want %s", member, err, want)
		}
	}
}
