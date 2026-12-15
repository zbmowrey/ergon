package contract

import (
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// redactOperation is admin.redact (04#6, E-7): REST only (MCP-16).
func redactOperation() Operation {
	return Operation{Name: ops.OpAdminRedact, args: redactMembers(), Result: Redaction(), Status: http.StatusOK}
}

// redactMembers are admin.redact's arguments (04#6, E-7).
func redactMembers() []member {
	return []member{
		req("entity", described(oneOfWords("task", "comment", "attachment"), "The kind of row that holds the content.")),
		req("id", described(str(), "The row's id; a task may be named by its key.")),
		req("field", described(str(), "The field to redact: a text field of the task, a comment's body, or an attachment's text field or content (its bytes).")),
		req("reason", described(str(), "Why the content is redacted; the event keeps it, never the content.")),
	}
}

// Redaction is admin.redact's answer.
func Redaction() *Schema {
	return object("What was redacted, and the seq of the redaction's event.",
		req("entity", str()), req("id", id()), req("field", str()), req("event_seq", integer()))
}
