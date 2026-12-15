package transport_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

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

func TestAttachmentJSONCarriesAFilesFieldsAndItsRemoval(t *testing.T) {
	removed, by := time.Date(2026, 12, 14, 1, 2, 3, 0, time.UTC), uuid.Must(uuid.NewV7())
	size, sum := int64(3), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	got := transport.AttachmentJSON(domain.Attachment{
		Kind: domain.AttachmentFile, Role: domain.RoleContext, FileName: new("a.txt"), MediaType: new("text/plain"),
		SizeBytes: &size, SHA256: &sum, RemovedAt: &removed, RemovedBy: &by,
	})
	if got["file_name"] != "a.txt" || got["size_bytes"] != size || got["sha256"] != sum || got["removed_at"] != "2026-12-14T01:02:03.000000Z" || got["removed_by"] != by.String() {
		t.Errorf("got %v", got)
	}
}
