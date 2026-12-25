package rest

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// taskCreate files a task (04#6.1): the body is the task's fields by name, and reason, the
// event's why (OP-7). It answers 201 with the task, every field sent, nulls too (API-01), and url,
// the link to its detail pane (P-01 criterion 1).
func (a *api) taskCreate(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if !readJSON(w, r, &body) {
		return
	}
	var reason *string
	if raw, ok := body["reason"]; ok {
		delete(body, "reason")
		if err := json.Unmarshal(raw, &reason); err != nil {
			badParameter(w, r, "reason", domain.FieldWrongType, "reason must be a string or null.")
			return
		}
	}
	inherit, err := transport.DecodeInherit(body)
	if err != nil {
		fail(w, r, err)
		return
	}
	fields, err := transport.DecodeTaskInput(body)
	if err != nil {
		fail(w, r, err)
		return
	}
	t, err := a.core.CreateTask(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.TaskInput{Fields: fields, Inherit: inherit, Reason: reason})
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Location", Prefix+"/tasks/"+t.ID.String())
	created := transport.TaskJSON(t)
	created["url"] = transport.TaskURL(a.appURL, t.Key)
	writeJSON(w, http.StatusCreated, created)
}

// taskUpdate changes the named fields of a task (04#6.1): the body is the fields by name, null to
// clear, with expected_version, reason and on_behalf_of beside them. It answers 200 with the task.
func (a *api) taskUpdate(w http.ResponseWriter, r *http.Request) {
	relayed[ops.TaskUpdate, ops.TaskUpdated]{
		decode: transport.DecodeTaskUpdate, call: a.core.UpdateTask, status: http.StatusOK,
		answer: func(got ops.TaskUpdated) map[string]any { return transport.TaskJSON(got.Task) },
	}.serve(w, r)
}

// taskGet reads one task by its id or its key (OP-2), with the lists of include (04#7.4), or
// with view=summary its summary view (P-20).
func (a *api) taskGet(w http.ResponseWriter, r *http.Request) {
	include, problem := transport.ParseInclude(r.URL.Query()["include"])
	if problem != "" {
		badParameter(w, r, "include", domain.FieldNotAllowed, problem)
		return
	}
	summary, field, problem := transport.ParseView(r.URL.Query().Get("view"), include)
	if problem != "" {
		badParameter(w, r, field, domain.FieldNotAllowed, problem)
		return
	}
	if summary {
		a.taskSummary(w, r)
		return
	}
	got, err := a.core.GetTaskWith(r.Context(), transport.Caller(r, domain.SurfaceAPI), r.PathValue("task"), include)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.TaskWithJSON(got, domain.SurfaceAPI))
}

// taskSummary answers task.get's summary view (P-20, 05#6 TaskSummary).
func (a *api) taskSummary(w http.ResponseWriter, r *http.Request) {
	got, err := a.core.SummarizeTask(r.Context(), transport.Caller(r, domain.SurfaceAPI), r.PathValue("task"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.TaskSummaryViewJSON(got, a.appURL))
}

// taskList answers a page of tasks (04#7): the summary view unless view=full, and next_cursor,
// null on the last page. An argument it cannot read is 400 invalid_parameter naming it (04#7.2).
func (a *api) taskList(w http.ResponseWriter, r *http.Request) {
	args, err := transport.ParseTaskList(r.URL.Query())
	if p := (*transport.ParamError)(nil); errors.As(err, &p) {
		badParameter(w, r, p.Name, p.Code, p.Name+" "+p.Problem+".")
		return
	}
	page, err := a.core.ListTasks(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.TaskList{
		Query: args.Query, Parent: args.Parent, CreatedBy: args.CreatedBy, After: args.After, Limit: args.Limit, QueryID: args.QueryID,
		Attention: args.Attention, FlagCodes: args.FlagCodes,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(page.Tasks))
	for i, t := range page.Tasks {
		row := transport.TaskSummaryJSON(t)
		if args.Full {
			row = transport.TaskJSON(t)
		}
		items = append(items, transport.WithFlags(row, transport.FlagsAt(page.Flags, i)))
	}
	var next any
	if c := page.NextCursor(); c != "" {
		next = c
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items, keyNextCursor: next})
}

// readJSON decodes an application/json body into v, or answers 415 or 400 and reports false.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusUnsupportedMediaType, Code: transport.CodeUnsupportedMediaType,
			Detail: "Send the body as application/json.",
		})
		return false
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		if transport.TooLarge(err) {
			fail(w, r, err)
			return false
		}
		badParameter(w, r, "", domain.FieldWrongType, "The body is not a JSON object: "+err.Error())
		return false
	}
	return true
}

// badParameter is the 400 invalid_parameter of a parameter or body member the route cannot read,
// named in errors with its code like a field of validation_failed (04#10); field "" is the whole
// body (an empty JSON Pointer).
func badParameter(w http.ResponseWriter, r *http.Request, field string, code domain.FieldCode, detail string) {
	transport.WriteProblem(w, r, transport.Problem{
		Status: http.StatusBadRequest, Code: transport.CodeInvalidParameter, Detail: detail,
		Extra: map[string]any{"errors": []map[string]string{{"field": field, "code": string(code), "message": detail}}},
	})
}
