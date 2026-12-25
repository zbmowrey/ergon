package services

import (
	"errors"
	"net/url"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TaskListQuery reads a dashboard address's query as task.list's arguments, by the same names
// REST takes (07 V-5, SV-3), so the shell need not import the transport. An argument it cannot
// read is an error that names it.
func TaskListQuery(values url.Values) (ops.TaskList, error) {
	args, err := transport.ParseTaskList(values)
	if err != nil {
		return ops.TaskList{}, err
	}
	return ops.TaskList{
		Query: args.Query, Attention: args.Attention, FlagCodes: args.FlagCodes, Parent: args.Parent, CreatedBy: args.CreatedBy, After: args.After, Limit: args.Limit, QueryID: args.QueryID,
	}, nil
}

// RefuseFilters is the error that names the first of these task.list filters the address sends, for a
// page that cannot apply them: a filter silently ignored shows the wrong tasks (04#7.2).
func RefuseFilters(values url.Values, names ...string) error {
	for _, n := range names {
		if values.Has(n) {
			return &transport.ParamError{Name: n, Code: domain.FieldUnknown, Problem: "cannot be used here"}
		}
	}
	return nil
}

// Unstorable reports whether s is text no store can hold: a NUL character, or bytes that are not
// UTF-8.
func Unstorable(s string) bool {
	return transport.Unstorable(s)
}

// UnstorableQuery reports whether an address's query holds such text.
func UnstorableQuery(values url.Values) bool {
	_, found := transport.UnstorableParam(values)
	return found
}

// TaskRow is a task as one row of the List: task.list's summary view (04#7.3).
func TaskRow(t domain.Task) map[string]any {
	return transport.TaskSummaryJSON(t)
}

// ApprovalRow is a task as the owner approves it with a passkey: its summary and, under brief, the text
// a worker would follow (02#11.1), so that nothing is signed unseen.
func ApprovalRow(t domain.Task) map[string]any {
	row, full, brief := transport.TaskSummaryJSON(t), transport.TaskJSON(t), map[string]any{}
	for name := range strings.FieldsSeq("owner_words repo parent_id source_url risk goal scope allowed_changes verification prohibited data_handling known_context deliverable escalation") {
		if full[name] != nil {
			brief[name] = full[name]
		}
	}
	row["brief"] = brief
	return row
}

// WithFlags is a task's JSON with its flags and attention (W6-07), for a page that shows markers.
func WithFlags(task map[string]any, s domain.FlagSet) map[string]any {
	return transport.WithFlags(task, s)
}

// FlagsAt is the i-th task's flags of a page, none when the page carries none.
func FlagsAt(flags []domain.FlagSet, i int) domain.FlagSet {
	return transport.FlagsAt(flags, i)
}

// QuestionRow is a question as a page lists it: the same fields as question.list's (04#7).
func QuestionRow(v ops.QuestionView) map[string]any {
	return transport.QuestionJSON(v)
}

// Problem is the sentence a page shows for a refusal or an argument it could not read, and false
// for any other error (the page then fails as a whole).
func Problem(err error) (string, bool) {
	if p := (*transport.ParamError)(nil); errors.As(err, &p) {
		return p.Error() + ".", true
	}
	if r, ok := domain.RefusalOf(err); ok {
		return r.Error(), true
	}
	return "", false
}

// FileHeaders are the headers a stored file's bytes go to the browser with: REST's (04#9), but
// kept in no cache, so a file is not read again after signing out or after a redaction.
func FileHeaders(a domain.Attachment) map[string]string {
	h := transport.FileHeaders(a)
	h["Cache-Control"] = "private, no-store"
	return h
}

// FileOpens reports whether the browser shows the stored file in place; any other is saved (AT-3).
func FileOpens(a domain.Attachment) bool {
	return a.MediaType != nil && transport.Inline(*a.MediaType)
}
