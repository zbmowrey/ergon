package transport

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The names an attachment's JSON shares with other rows.
const (
	fieldDescription = "description"
	fieldReason      = "reason"
	fieldAttemptID   = "attempt_id"
	fieldTitle       = "title"
	fieldTaskID      = "task_id"
	fieldKind        = "kind"
	fieldRepo        = "repo"
)

// AttachmentJSON is a as the fields of 02#9 but storage_key, which no answer carries. The fields
// of a file, of a comment or attempt and of removal are null until the operations that set them
// (attachment.upload, comment.add, attachment.remove) exist.
func AttachmentJSON(a domain.Attachment) map[string]any {
	return map[string]any{
		"id": a.ID.String(), fieldTaskID: a.TaskID.String(), "comment_id": nil, fieldAttemptID: nil, fieldKind: a.Kind, "role": a.Role,
		fieldTitle: orNil(a.Title), fieldDescription: orNil(a.Description), "url": orNil(a.URL), fieldRepo: orNil(a.Repo),
		"path": orNil(a.Path), "ref": orNil(a.Ref), "locator": orNil(a.Locator), "external_system": orNil(a.ExternalSystem),
		"external_id": orNil(a.ExternalID), "file_name": nil, "media_type": nil, "size_bytes": nil, "sha256": nil,
		"added_by": a.AddedBy.String(), fieldCreatedAt: wire(a.CreatedAt), "removed_at": nil, "removed_by": nil,
	}
}

// attachmentFields are the members attachment.add reads by name, with where each goes.
func attachmentFields(in *ops.AttachmentAdd) map[string]any {
	a := &in.Attachment
	return map[string]any{
		fieldKind: &a.Kind, "role": &a.Role, fieldTitle: &a.Title, fieldDescription: &a.Description, "url": &a.URL, fieldRepo: &a.Repo,
		"path": &a.Path, "ref": &a.Ref, "locator": &a.Locator, "external_system": &a.ExternalSystem,
		"external_id": &a.ExternalID, fieldReason: &in.Reason,
	}
}

// attachmentSetByErgon are the fields of 02#9 a caller never writes (OP-6); attachmentLater are
// the ones whose operations are not built: a file's name arrives with its bytes, a comment or an
// attempt with theirs.
var (
	attachmentSetByErgon = []string{ //nolint:gochecknoglobals // a read-only list of names
		"id", fieldTaskID, fieldAttemptID, "media_type", "size_bytes", "sha256", "storage_key", "added_by", "created_at", "removed_at", "removed_by",
	}
	attachmentLater = []string{"comment_id", "file_name", "attempt", "comment"} //nolint:gochecknoglobals // a read-only list of names
)

// DecodeAttachmentAdd reads attachment.add's arguments from JSON by name, the same on REST (the
// body with the path's task) and MCP (the tool's arguments): kind and the fields of the kind, null
// leaving a field out, and reason. Every field it cannot take is named: unknown, set by Ergon (the
// refusal field_not_writable), or one whose operation is built later.
func DecodeAttachmentAdd(task string, raw map[string]json.RawMessage) (ops.AttachmentAdd, error) {
	in := ops.AttachmentAdd{Task: task}
	dest := attachmentFields(&in)
	var p []domain.FieldProblem
	code := domain.CodeValidationFailed
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		into, known := dest[name]
		switch {
		case slices.Contains(attachmentSetByErgon, name):
			code = domain.CodeFieldNotWritable
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldNotWritable, Problem: "is not writable"})
		case slices.Contains(attachmentLater, name):
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldNotAllowed, Problem: "is not taken by attachment.add yet"})
		case !known:
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: "is not a field of an attachment"})
		case json.Unmarshal(raw[name], into) != nil:
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "must be a string or null"})
		}
	}
	if len(p) == 0 {
		return in, nil
	}
	return in, &domain.RefusalError{Code: code, Detail: "the attachment is not valid", Fields: p}
}
