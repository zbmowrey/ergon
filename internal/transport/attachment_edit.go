package transport

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// DecodeAttachmentEdit reads attachment.update's arguments by name, as both surfaces send them:
// the reason, and each of title, description and role that is given (null clears). A name that is
// none of them is the core's to refuse.
func DecodeAttachmentEdit(ref string, raw map[string]json.RawMessage) (ops.AttachmentUpdate, error) {
	in := ops.AttachmentUpdate{Attachment: ref, Edit: domain.AttachmentEdit{Set: map[string]*string{}}}
	var p []domain.FieldProblem
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		var v *string
		if json.Unmarshal(raw[name], &v) != nil {
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "must be a string or null"})
			continue
		}
		if name == fieldReason {
			in.Reason = v
			continue
		}
		in.Edit.Set[name] = v
	}
	if len(p) > 0 {
		return in, &domain.RefusalError{Code: domain.CodeValidationFailed, Detail: "the attachment's change is not valid", Fields: p}
	}
	return in, nil
}
