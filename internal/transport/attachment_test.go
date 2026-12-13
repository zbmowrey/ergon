package transport_test

import (
	"encoding/json"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

func TestDecodeAttachmentAddReadsTheFieldsByName(t *testing.T) {
	in, err := transport.DecodeAttachmentAdd("ERG-1", map[string]json.RawMessage{
		"kind": json.RawMessage(`"commit"`), "repo": json.RawMessage(`"o/r"`), "ref": json.RawMessage(`"0123abc"`),
		"title": json.RawMessage(`null`), "reason": json.RawMessage(`"why"`),
	})
	if err != nil || in.Task != "ERG-1" || in.Attachment.Kind != "commit" || *in.Attachment.Repo != "o/r" || in.Attachment.Title != nil || *in.Reason != "why" {
		t.Errorf("got %+v, %v", in, err)
	}
}

func TestDecodeAttachmentAddNamesEveryFieldItCannotTake(t *testing.T) {
	for name, want := range map[string]struct {
		code  domain.Code
		field domain.FieldCode
	}{
		"added_by":  {domain.CodeFieldNotWritable, domain.FieldNotWritable},
		"sha256":    {domain.CodeFieldNotWritable, domain.FieldNotWritable},
		"file_name": {domain.CodeValidationFailed, domain.FieldNotAllowed},
		"comment":   {domain.CodeValidationFailed, domain.FieldNotAllowed},
		"nope":      {domain.CodeValidationFailed, domain.FieldUnknown},
		"url":       {domain.CodeValidationFailed, domain.FieldWrongType},
	} {
		_, err := transport.DecodeAttachmentAdd("ERG-1", map[string]json.RawMessage{name: json.RawMessage("7")})
		r, ok := domain.RefusalOf(err)
		if !ok || r.Code != want.code || len(r.Fields) != 1 || r.Fields[0].Field != name || r.Fields[0].Code != want.field {
			t.Errorf("%s: %v; want %s with the field %s", name, err, want.code, want.field)
		}
	}
}
