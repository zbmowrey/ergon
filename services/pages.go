package services

import (
	"errors"
	"net/url"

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
		Query: args.Query, Parent: args.Parent, CreatedBy: args.CreatedBy, After: args.After, Limit: args.Limit, QueryID: args.QueryID,
	}, nil
}

// TaskRow is a task as one row of the List: task.list's summary view (04#7.3).
func TaskRow(t domain.Task) map[string]any {
	return transport.TaskSummaryJSON(t)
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
