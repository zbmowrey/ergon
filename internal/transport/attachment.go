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

// AttachmentJSON is a as the fields of 02#9 but storage_key, which no answer carries. comment_id
// and attempt_id are null until an attachment can belong to a comment or an attempt.
func AttachmentJSON(a domain.Attachment) map[string]any {
	out := map[string]any{
		"id": a.ID.String(), fieldTaskID: a.TaskID.String(), "comment_id": nil, fieldAttemptID: nil, fieldKind: a.Kind, "role": a.Role,
		fieldTitle: orNil(a.Title), fieldDescription: orNil(a.Description), "url": orNil(a.URL), fieldRepo: orNil(a.Repo),
		"path": orNil(a.Path), "ref": orNil(a.Ref), "locator": orNil(a.Locator), "external_system": orNil(a.ExternalSystem),
		"external_id": orNil(a.ExternalID), "file_name": orNil(a.FileName), "media_type": orNil(a.MediaType), "size_bytes": nil,
		"sha256": orNil(a.SHA256), "added_by": a.AddedBy.String(), fieldCreatedAt: wire(a.CreatedAt), "removed_at": nil, "removed_by": nil,
	}
	if a.SizeBytes != nil {
		out["size_bytes"] = *a.SizeBytes
	}
	if a.RemovedAt != nil {
		out["removed_at"] = wire(*a.RemovedAt)
	}
	if a.RemovedBy != nil {
		out["removed_by"] = a.RemovedBy.String()
	}
	return out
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
	return in, decodeNamed(raw, attachmentFields(&in), named{ergon: attachmentSetByErgon, later: attachmentLater, op: "attachment.add", row: "an attachment", what: "attachment"})
}

// named is what decodeNamed knows of an operation's members: those Ergon sets, those whose
// operation is built later, and the names it says them with.
type named struct {
	ergon, later  []string
	op, row, what string
}

// decodeNamed reads raw into dest by name, each a string or null. Every member it cannot take is
// named: set by Ergon (the refusal field_not_writable), built later, unknown, or of the wrong type.
func decodeNamed(raw map[string]json.RawMessage, dest map[string]any, n named) error {
	var p []domain.FieldProblem
	code := domain.CodeValidationFailed
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		into, known := dest[name]
		switch {
		case slices.Contains(n.ergon, name):
			code = domain.CodeFieldNotWritable
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldNotWritable, Problem: "is not writable"})
		case slices.Contains(n.later, name):
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldNotAllowed, Problem: "is not taken by " + n.op + " yet"})
		case !known:
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldUnknown, Problem: "is not a field of " + n.row})
		case json.Unmarshal(raw[name], into) != nil:
			p = append(p, domain.FieldProblem{Field: name, Code: domain.FieldWrongType, Problem: "must be a string or null"})
		}
	}
	if len(p) == 0 {
		return nil
	}
	return &domain.RefusalError{Code: code, Detail: "the " + n.what + " is not valid", Fields: p}
}
