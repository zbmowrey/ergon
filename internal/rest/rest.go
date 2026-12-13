package rest

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// Prefix is where the API lives (04#1). The shell mounts the handler for every path under it.
const Prefix = "/api/v1"

// Route is one REST route of a catalogue operation (PL-6: the routes are driven from the
// catalogue; parity is tested against it).
type Route struct {
	Op     string
	Method string
	Path   string // under Prefix, in http.ServeMux syntax
	Limit  transport.Limit
	handle func(a *api, w http.ResponseWriter, r *http.Request)
}

var routes = []Route{ //nolint:gochecknoglobals // a read-only route and status table, never written after init
	{Op: ops.OpTaskCreate, Method: http.MethodPost, Path: "/tasks", Limit: transport.LimitJSON, handle: (*api).taskCreate},
	{Op: ops.OpTaskGet, Method: http.MethodGet, Path: "/tasks/{task}", Limit: transport.LimitJSON, handle: (*api).taskGet},
	{Op: ops.OpTaskHistory, Method: http.MethodGet, Path: "/tasks/{task}/history", Limit: transport.LimitJSON, handle: (*api).taskHistory},
	{Op: ops.OpEventList, Method: http.MethodGet, Path: "/events", Limit: transport.LimitJSON, handle: (*api).eventList},
	{Op: ops.OpActorSave, Method: http.MethodPut, Path: "/actors/{actor}", Limit: transport.LimitJSON, handle: (*api).actorSave},
	{Op: ops.OpActorDisable, Method: http.MethodPost, Path: "/actors/{actor}/disable", Limit: transport.LimitJSON, handle: (*api).actorDisable},
	{Op: ops.OpActorList, Method: http.MethodGet, Path: "/actors", Limit: transport.LimitJSON, handle: (*api).actorList},
	{Op: ops.OpActorMe, Method: http.MethodGet, Path: "/actors/me", Limit: transport.LimitJSON, handle: (*api).actorMe},
	{Op: ops.OpLaneSave, Method: http.MethodPut, Path: "/lanes/{lane}", Limit: transport.LimitJSON, handle: (*api).laneSave},
	{Op: ops.OpLaneArchive, Method: http.MethodPost, Path: "/lanes/{lane}/archive", Limit: transport.LimitJSON, handle: (*api).laneArchive},
	{Op: ops.OpLaneList, Method: http.MethodGet, Path: "/lanes", Limit: transport.LimitJSON, handle: (*api).laneList},
	{Op: ops.OpTagUpdate, Method: http.MethodPatch, Path: "/tags/{tag}", Limit: transport.LimitJSON, handle: (*api).tagUpdate},
	{Op: ops.OpTagList, Method: http.MethodGet, Path: "/tags", Limit: transport.LimitJSON, handle: (*api).tagList},
	{Op: ops.OpCredentialIssue, Method: http.MethodPost, Path: "/credentials", Limit: transport.LimitJSON, handle: (*api).credentialIssue},
	{Op: ops.OpCredentialList, Method: http.MethodGet, Path: "/credentials", Limit: transport.LimitJSON, handle: (*api).credentialList},
	{Op: ops.OpCredentialRevoke, Method: http.MethodPost, Path: "/credentials/{credential}/revoke", Limit: transport.LimitJSON, handle: (*api).credentialRevoke},
}

// Routes lists the REST routes, for the parity test and the contract file.
func Routes() []Route {
	return append([]Route(nil), routes...)
}

type api struct {
	core *ops.Core
}

// New returns the REST adapter: an http.Handler with the routes above, each behind its limit,
// all behind transport's request id and bearer guard. A path or method it does not know gets a
// problem document, never the standard library's text.
func New(core *ops.Core, cfg transport.Config) http.Handler {
	a := &api{core: core}
	mux := http.NewServeMux()
	for _, rt := range routes {
		handle := rt.handle
		mux.Handle(rt.Method+" "+Prefix+rt.Path, transport.Limited(rt.Limit, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handle(a, w, r)
		})))
	}
	return transport.RequestID(transport.Guard(cfg)(unmatched(mux)))
}

// unmatched answers a request no route matches with a 404 or 405 problem (with Allow), instead
// of the mux's plain text, and never with a redirect.
func unmatched(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		peek := &peekWriter{header: http.Header{}}
		mux.ServeHTTP(peek, r)
		if peek.status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", peek.header.Get("Allow"))
			transport.WriteProblem(w, r, transport.Problem{
				Status: http.StatusMethodNotAllowed, Code: transport.CodeMethodNotAllowed,
				Detail: r.Method + " is not allowed here; see the Allow header.",
			})
			return
		}
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusNotFound, Code: transport.CodeNotFound, Detail: "No route matches " + r.URL.Path + ".",
		})
	})
}

// peekWriter keeps the status and headers the mux would answer with and drops its body.
type peekWriter struct {
	header http.Header
	status int
}

func (p *peekWriter) Header() http.Header         { return p.header }
func (p *peekWriter) WriteHeader(status int)      { p.status = status }
func (p *peekWriter) Write(b []byte) (int, error) { return len(b), nil }

// fail answers err: a refusal as its problem (PL-5), a body over its limit as 413, a request
// past its deadline as 503, a key still in flight as 409 idempotency_in_progress (IK-5), anything else as 500 with only the request id, logged.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	if ref, ok := domain.RefusalOf(err); ok {
		transport.WriteProblem(w, r, refusalProblem(ref))
		return
	}
	switch {
	case errors.Is(err, ops.ErrIdempotencyInFlight):
		w.Header().Set("Retry-After", "1")
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusConflict, Code: transport.CodeIdempotencyInProgress,
			Detail: "A call with this idempotency key is still running; send it again with the same key shortly.",
		})
	case transport.TooLarge(err):
		var tooLarge *http.MaxBytesError
		errors.As(err, &tooLarge)
		limit := transport.LimitJSON
		limit.Body = tooLarge.Limit
		if limit.Body == transport.LimitUpload.Body {
			limit = transport.LimitUpload
		}
		transport.WriteProblem(w, r, transport.TooLargeProblem(limit))
	case errors.Is(err, context.DeadlineExceeded), errors.Is(r.Context().Err(), context.DeadlineExceeded):
		w.Header().Set("Retry-After", "1")
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusServiceUnavailable, Code: transport.CodeUnavailable,
			Detail: "The request ran out of time and was rolled back; retry it with the same idempotency key.",
		})
	default:
		// The log handler adds request_id from the context (W1-16b), so it is not repeated here.
		slog.ErrorContext(r.Context(), "rest: internal error", "method", r.Method, "path", r.URL.Path, "error", err)
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusInternalServerError, Code: transport.CodeInternal,
			Detail: "Something failed inside Ergon; retry with the same idempotency key, or report the request id.",
		})
	}
}

// statusOf maps the refusal codes of 02#16.4 to their HTTP status (04#10).
var statusOf = map[domain.Code]int{ //nolint:gochecknoglobals // a read-only route and status table, never written after init
	domain.CodeValidationFailed: http.StatusUnprocessableEntity,
	domain.CodeNotFound:         http.StatusNotFound,
	domain.CodeForbidden:        http.StatusForbidden,
	domain.CodeLimitExceeded:    http.StatusUnprocessableEntity,
	domain.CodeDuplicate:        http.StatusConflict,
}

func refusalProblem(ref *domain.RefusalError) transport.Problem {
	p := transport.Problem{Status: statusOf[ref.Code], Code: string(ref.Code), Detail: ref.Detail, Extra: map[string]any{}}
	if p.Status == 0 {
		p.Status = http.StatusUnprocessableEntity
	}
	if len(ref.Fields) > 0 {
		errs := make([]map[string]any, 0, len(ref.Fields))
		for _, f := range ref.Fields {
			errs = append(errs, fieldError(f))
		}
		p.Extra["errors"] = errs
	}
	if ref.Code == domain.CodeLimitExceeded {
		p.Extra["limit"], p.Extra["max"] = ref.Limit, ref.Max
		if ref.Limit == domain.LimitFile || ref.Limit == "body" {
			p.Status = http.StatusRequestEntityTooLarge // 04#10: 413 for a body or a file
		}
	}
	return p
}

// fieldError is one entry of a problem's errors: the field, its code and the sentence, and for a
// field over a size limit the limit (S-07 criterion 2, S-08 criterion 1).
func fieldError(f domain.FieldProblem) map[string]any {
	e := map[string]any{"field": f.Field, "code": string(f.Code), "message": f.Problem}
	if f.Max != 0 {
		e["max"] = f.Max
	}
	return e
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(errors.Join(errors.New("rest: a response did not encode"), err)) // only our own types are encoded
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)+1))
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}
