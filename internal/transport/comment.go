package transport

import (
	"encoding/json"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// CommentJSON is c as the fields of 02#8; attempt_id and edited_at are null until they exist.
func CommentJSON(c domain.Comment) map[string]any {
	return map[string]any{
		"id": c.ID.String(), fieldTaskID: c.TaskID.String(), fieldAttemptID: nil, fieldAuthor: c.Author.String(),
		fieldOnBehalfOf: orNil(c.OnBehalfOf), fieldKind: c.Kind, fieldBody: c.Body, "reply_to": orNil(c.ReplyTo),
		fieldCreatedAt: wire(c.CreatedAt), "edited_at": orNil(c.EditedAt), "version": c.Version,
	}
}

// The members of a comment that more than one shape names.
const (
	commentWhat = "comment"
	fieldAuthor = "author"
	fieldBody   = "body"
)

// DecodeCommentEdit reads comment.edit's arguments beside the comment's id, on REST and MCP alike.
func DecodeCommentEdit(comment string, raw map[string]json.RawMessage) (ops.CommentEdit, string, error) {
	in := ops.CommentEdit{Comment: comment}
	var behalf *string
	dest := map[string]any{
		fieldBody: &in.Body, domain.FieldExpectedVersion: &in.ExpectedVersion, fieldReason: &in.Reason, fieldOnBehalfOf: &behalf,
	}
	err := decodeNamed(raw, dest, named{ergon: commentSetByErgon, later: commentLater, op: "comment.edit", row: "a comment", what: commentWhat})
	if err != nil || behalf == nil {
		return in, "", err
	}
	return in, *behalf, nil
}

// commentSetByErgon are fields a caller never writes (OP-6); commentLater waits for attempts.
var (
	commentSetByErgon = []string{"id", fieldTaskID, fieldAttemptID, "author", fieldCreatedAt, "edited_at", "version"} //nolint:gochecknoglobals // a read-only list of names
	commentLater      = []string{"attempt"}                                                                           //nolint:gochecknoglobals // a read-only list of names
)

// CommentAfter reads comment.list's after, the same on REST and MCP: an RFC 3339 time, nil when
// it is left out; a *ParamError when it is not one.
func CommentAfter(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil, &ParamError{Name: "after", Code: domain.FieldMalformed, Problem: "must be an RFC 3339 time with its zone"}
	}
	return new(domain.StorageTime(t)), nil
}

// DecodeCommentAdd reads comment.add's arguments from JSON by name, the same on REST (the body
// with the path's task) and MCP (the tool's arguments): kind, body, reply_to and reason, and
// on_behalf_of, which it returns for the caller record (A-3). Every member it cannot take is named.
func DecodeCommentAdd(task string, raw map[string]json.RawMessage) (ops.CommentAdd, string, error) {
	in := ops.CommentAdd{Task: task}
	var behalf *string
	dest := map[string]any{
		fieldKind: &in.Comment.Kind, fieldBody: &in.Comment.Body, "reply_to": &in.Comment.ReplyTo, fieldReason: &in.Reason, fieldOnBehalfOf: &behalf,
	}
	err := decodeNamed(raw, dest, named{ergon: commentSetByErgon, later: commentLater, op: "comment.add", row: "a comment", what: commentWhat})
	if err != nil || behalf == nil {
		return in, "", err
	}
	return in, *behalf, nil
}
