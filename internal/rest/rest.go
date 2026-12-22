package rest

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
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
	{Op: ops.OpTaskCreateBatch, Method: http.MethodPost, Path: "/tasks/create_batch", Limit: transport.LimitBatch, handle: (*api).taskCreateBatch},
	{Op: ops.OpTaskUpdate, Method: http.MethodPatch, Path: "/tasks/{task}", Limit: transport.LimitJSON, handle: (*api).taskUpdate},
	{Op: ops.OpTaskReady, Method: http.MethodPost, Path: "/tasks/{task}/ready", Limit: transport.LimitJSON, handle: (*api).taskReady},
	{Op: ops.OpTaskDecideApproval, Method: http.MethodPost, Path: "/tasks/{task}/decide_approval", Limit: transport.LimitJSON, handle: (*api).taskDecideApproval},
	{Op: ops.OpTaskUnready, Method: http.MethodPost, Path: "/tasks/{task}/unready", Limit: transport.LimitJSON, handle: (*api).taskUnready},
	{Op: ops.OpTaskBlock, Method: http.MethodPost, Path: "/tasks/{task}/block", Limit: transport.LimitJSON, handle: (*api).taskBlock},
	{Op: ops.OpTaskUnblock, Method: http.MethodPost, Path: "/tasks/{task}/unblock", Limit: transport.LimitJSON, handle: (*api).taskUnblock},
	{Op: ops.OpTaskClose, Method: http.MethodPost, Path: "/tasks/{task}/close", Limit: transport.LimitJSON, handle: (*api).taskClose},
	{Op: ops.OpTaskReopen, Method: http.MethodPost, Path: "/tasks/{task}/reopen", Limit: transport.LimitJSON, handle: (*api).taskReopen},
	{Op: ops.OpTaskDelete, Method: http.MethodPost, Path: "/tasks/{task}/delete", Limit: transport.LimitJSON, handle: (*api).taskDelete},
	{Op: ops.OpTaskRestore, Method: http.MethodPost, Path: "/tasks/{task}/restore", Limit: transport.LimitJSON, handle: (*api).taskRestore},
	{Op: ops.OpTaskDrop, Method: http.MethodPost, Path: "/tasks/{task}/drop", Limit: transport.LimitJSON, handle: (*api).taskDrop},
	{Op: ops.OpTaskMove, Method: http.MethodPost, Path: "/tasks/{task}/move", Limit: transport.LimitJSON, handle: (*api).taskMove},
	{Op: ops.OpTaskGet, Method: http.MethodGet, Path: "/tasks/{task}", Limit: transport.LimitJSON, handle: (*api).taskGet},
	{Op: ops.OpTaskList, Method: http.MethodGet, Path: "/tasks", Limit: transport.LimitJSON, handle: (*api).taskList},
	{Op: ops.OpTaskSearch, Method: http.MethodGet, Path: "/tasks/search", Limit: transport.LimitJSON, handle: (*api).taskSearch},
	{Op: ops.OpQueueClaim, Method: http.MethodPost, Path: "/queue/claim", Limit: transport.LimitJSON, handle: (*api).queueClaim},
	{Op: ops.OpQueuePeek, Method: http.MethodGet, Path: "/queue/peek", Limit: transport.LimitJSON, handle: (*api).queuePeek},
	{Op: ops.OpFlowSummary, Method: http.MethodGet, Path: "/flow/summary", Limit: transport.LimitJSON, handle: (*api).flowSummary},
	{Op: ops.OpAttemptStart, Method: http.MethodPost, Path: "/attempts/{attempt}/start", Limit: transport.LimitJSON, handle: (*api).attemptStart},
	{Op: ops.OpAttemptHeartbeat, Method: http.MethodPost, Path: "/attempts/{attempt}/heartbeat", Limit: transport.LimitJSON, handle: (*api).attemptHeartbeat},
	{Op: ops.OpAttemptFinish, Method: http.MethodPost, Path: "/attempts/{attempt}/finish", Limit: transport.LimitJSON, handle: (*api).attemptFinish},
	{Op: ops.OpAttemptRelease, Method: http.MethodPost, Path: "/attempts/{attempt}/release", Limit: transport.LimitJSON, handle: (*api).attemptRelease},
	{Op: ops.OpAttemptRecordUsage, Method: http.MethodPost, Path: "/attempts/{attempt}/record_usage", Limit: transport.LimitJSON, handle: (*api).attemptRecordUsage},
	{Op: ops.OpAttemptNudge, Method: http.MethodPost, Path: "/attempts/{attempt}/nudge", Limit: transport.LimitJSON, handle: (*api).attemptNudge},
	{Op: ops.OpAttemptGet, Method: http.MethodGet, Path: "/attempts/{attempt}", Limit: transport.LimitJSON, handle: (*api).attemptGet},
	{Op: ops.OpAttemptList, Method: http.MethodGet, Path: "/attempts", Limit: transport.LimitJSON, handle: (*api).attemptList},
	{Op: ops.OpReviewAccept, Method: http.MethodPost, Path: "/tasks/{task}/review/accept", Limit: transport.LimitJSON, handle: (*api).reviewAccept},
	{Op: ops.OpReviewRequestChanges, Method: http.MethodPost, Path: "/tasks/{task}/review/request_changes", Limit: transport.LimitJSON, handle: (*api).reviewRequestChanges},
	{Op: ops.OpQuestionAsk, Method: http.MethodPost, Path: "/tasks/{task}/questions", Limit: transport.LimitJSON, handle: (*api).questionAsk},
	{Op: ops.OpQuestionAnswer, Method: http.MethodPost, Path: "/questions/{question}/answer", Limit: transport.LimitJSON, handle: (*api).questionAnswer},
	{Op: ops.OpQuestionWithdraw, Method: http.MethodPost, Path: "/questions/{question}/withdraw", Limit: transport.LimitJSON, handle: (*api).questionWithdraw},
	{Op: ops.OpQuestionList, Method: http.MethodGet, Path: "/questions", Limit: transport.LimitJSON, handle: (*api).questionList},
	{Op: ops.OpTaskBundle, Method: http.MethodGet, Path: "/tasks/{task}/bundle", Limit: transport.LimitJSON, handle: (*api).taskBundle},
	{Op: ops.OpTaskTag, Method: http.MethodPost, Path: "/tasks/{task}/tag", Limit: transport.LimitJSON, handle: (*api).taskTag},
	{Op: ops.OpTaskUntag, Method: http.MethodPost, Path: "/tasks/{task}/untag", Limit: transport.LimitJSON, handle: (*api).taskUntag},
	{Op: ops.OpTaskHistory, Method: http.MethodGet, Path: "/tasks/{task}/history", Limit: transport.LimitJSON, handle: (*api).taskHistory},
	{Op: ops.OpAttachmentAdd, Method: http.MethodPost, Path: "/tasks/{task}/attachments", Limit: transport.LimitJSON, handle: (*api).attachmentAdd},
	{Op: ops.OpAttachmentUpload, Method: http.MethodPost, Path: "/tasks/{task}/attachments/upload", Limit: transport.LimitUpload, handle: (*api).attachmentUpload},
	{Op: ops.OpAttachmentList, Method: http.MethodGet, Path: "/tasks/{task}/attachments", Limit: transport.LimitJSON, handle: (*api).attachmentList},
	{Op: ops.OpAttachmentGet, Method: http.MethodGet, Path: "/attachments/{attachment}", Limit: transport.LimitJSON, handle: (*api).attachmentGet},
	{Op: ops.OpAttachmentUpdate, Method: http.MethodPatch, Path: "/attachments/{attachment}", Limit: transport.LimitJSON, handle: (*api).attachmentUpdate},
	{Op: ops.OpAttachmentRemove, Method: http.MethodPost, Path: "/attachments/{attachment}/remove", Limit: transport.LimitJSON, handle: (*api).attachmentRemove},
	{Op: ops.OpAttachmentDownload, Method: http.MethodGet, Path: "/attachments/{attachment}/content", Limit: transport.LimitJSON, handle: (*api).attachmentDownload},
	{Op: ops.OpCommentAdd, Method: http.MethodPost, Path: "/tasks/{task}/comments", Limit: transport.LimitJSON, handle: (*api).commentAdd},
	{Op: ops.OpCommentEdit, Method: http.MethodPatch, Path: "/comments/{comment}", Limit: transport.LimitJSON, handle: (*api).commentEdit},
	{Op: ops.OpCommentList, Method: http.MethodGet, Path: "/tasks/{task}/comments", Limit: transport.LimitJSON, handle: (*api).commentList},
	{Op: ops.OpEventList, Method: http.MethodGet, Path: "/events", Limit: transport.LimitJSON, handle: (*api).eventList},
	{Op: ops.OpLinkAdd, Method: http.MethodPost, Path: "/links", Limit: transport.LimitJSON, handle: (*api).linkAdd},
	{Op: ops.OpLinkRemove, Method: http.MethodDelete, Path: "/links/{link}", Limit: transport.LimitJSON, handle: (*api).linkRemove},
	{Op: ops.OpActorSave, Method: http.MethodPut, Path: "/actors/{actor}", Limit: transport.LimitJSON, handle: (*api).actorSave},
	{Op: ops.OpActorDisable, Method: http.MethodPost, Path: "/actors/{actor}/disable", Limit: transport.LimitJSON, handle: (*api).actorDisable},
	{Op: ops.OpActorHold, Method: http.MethodPost, Path: "/actors/{actor}/hold", Limit: transport.LimitJSON, handle: (*api).actorHold},
	{Op: ops.OpActorUnhold, Method: http.MethodPost, Path: "/actors/{actor}/unhold", Limit: transport.LimitJSON, handle: (*api).actorUnhold},
	{Op: ops.OpActorList, Method: http.MethodGet, Path: "/actors", Limit: transport.LimitJSON, handle: (*api).actorList},
	{Op: ops.OpActorMe, Method: http.MethodGet, Path: "/actors/me", Limit: transport.LimitJSON, handle: (*api).actorMe},
	{Op: ops.OpLaneSave, Method: http.MethodPut, Path: "/lanes/{lane}", Limit: transport.LimitJSON, handle: (*api).laneSave},
	{Op: ops.OpLaneArchive, Method: http.MethodPost, Path: "/lanes/{lane}/archive", Limit: transport.LimitJSON, handle: (*api).laneArchive},
	{Op: ops.OpLaneList, Method: http.MethodGet, Path: "/lanes", Limit: transport.LimitJSON, handle: (*api).laneList},
	{Op: ops.OpTagUpdate, Method: http.MethodPatch, Path: "/tags/{tag}", Limit: transport.LimitJSON, handle: (*api).tagUpdate},
	{Op: ops.OpTagList, Method: http.MethodGet, Path: "/tags", Limit: transport.LimitJSON, handle: (*api).tagList},
	{Op: ops.OpAdminRedact, Method: http.MethodPost, Path: "/admin/redact", Limit: transport.LimitJSON, handle: (*api).adminRedact},
	{Op: ops.OpSettingSet, Method: http.MethodPut, Path: "/settings/{key}", Limit: transport.LimitJSON, handle: (*api).settingSet},
	{Op: ops.OpMetaDescribe, Method: http.MethodGet, Path: "/meta", Limit: transport.LimitJSON, handle: (*api).metaDescribe},
	{Op: ops.OpCredentialIssue, Method: http.MethodPost, Path: "/credentials", Limit: transport.LimitJSON, handle: (*api).credentialIssue},
	{Op: ops.OpCredentialList, Method: http.MethodGet, Path: "/credentials", Limit: transport.LimitJSON, handle: (*api).credentialList},
	{Op: ops.OpCredentialRevoke, Method: http.MethodPost, Path: "/credentials/{credential}/revoke", Limit: transport.LimitJSON, handle: (*api).credentialRevoke},
	{Op: ops.OpViewSave, Method: http.MethodPost, Path: "/views", Limit: transport.LimitJSON, handle: (*api).viewSave},
	{Op: ops.OpViewList, Method: http.MethodGet, Path: "/views", Limit: transport.LimitJSON, handle: (*api).viewList},
	{Op: ops.OpRunList, Method: http.MethodGet, Path: "/runs", Limit: transport.LimitJSON, handle: (*api).runList},
	{Op: ops.OpRunReport, Method: http.MethodPost, Path: "/runs", Limit: transport.LimitJSON, handle: (*api).runReport},
}

// Class is the rate a call of the route counts against (04#11): an upload's, else its
// operation's kind.
func (rt Route) Class() transport.Class {
	if rt.Limit == transport.LimitUpload {
		return transport.ClassUpload
	}
	if e, ok := ops.EntryNamed(rt.Op); ok && e.Kind == ops.KindRead {
		return transport.ClassRead
	}
	return transport.ClassWrite
}

// Routes lists the REST routes, for the parity test and the contract file.
func Routes() []Route {
	return append([]Route(nil), routes...)
}

// ContractPath is where the contract is served, to anyone and with no token (04#6).
const ContractPath = Prefix + "/openapi.yaml"

// Contract is openapi.yaml: the REST contract generated from the catalogue's contract and this
// table of routes (04#12, PL-7). The committed docs/openapi.yaml is this, byte for byte (G8).
func Contract() ([]byte, error) {
	spec, err := built()
	return slices.Clone(spec), err
}

// built is the contract, generated once per process: the routes and the catalogue are fixed at
// build time, and New (each test server) would otherwise generate it again.
var built = sync.OnceValues(func() ([]byte, error) { //nolint:gochecknoglobals // generated once per process and only read; callers get a copy
	rs := make([]contract.Route, 0, len(routes))
	for _, rt := range routes {
		rs = append(rs, contract.Route{Op: rt.Op, Method: rt.Method, Path: rt.Path})
	}
	return contract.OpenAPI(rs)
})

type api struct {
	core   *ops.Core
	appURL string
}

// New returns the REST adapter: an http.Handler with the routes above, each behind its limit,
// all behind transport's request id and bearer guard. A path or method it does not know gets a
// problem document, never the standard library's text.
func New(core *ops.Core, cfg transport.Config) http.Handler {
	spec, err := Contract()
	if err != nil {
		panic(errors.Join(errors.New("rest: the contract does not build"), err))
	}
	a := &api{core: core, appURL: cfg.AppURL}
	mux := http.NewServeMux()
	for _, rt := range routes {
		handle := rt.handle
		var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handle(a, w, r) })
		switch e, ok := ops.EntryNamed(rt.Op); {
		case ok && e.Kind == ops.KindWrite:
			h = replays(h)
		case ok:
			h = storable(h)
		}
		mux.Handle(rt.Method+" "+Prefix+rt.Path, transport.RateLimited(cfg.Rates, rt.Class(), transport.Limited(rt.Limit, h)))
	}
	guarded := transport.Guard(cfg)(unmatched(mux))
	return transport.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == ContractPath {
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write(spec)
			return
		}
		guarded.ServeHTTP(w, r)
	}))
}

// storable refuses a read whose query holds a NUL character with 400 invalid_parameter: no stored
// text has one, and PostgreSQL answers a filter that does with an error.
func storable(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, name := range slices.Sorted(maps.Keys(q)) {
			if slices.ContainsFunc(q[name], func(v string) bool { return strings.ContainsRune(v, 0) }) {
				badParameter(w, r, name, domain.FieldMalformed, name+" must not hold a NUL character.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// replays refuses a write sent without an Idempotency-Key with 400 idempotency_key_required
// (IK-1), and marks a write's answer that the core gave from the key's record with
// Idempotent-Replay: true (IK-4); the status and body are those of the first answer.
func replays(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(transport.IdempotencyKeyHeader) == "" {
			transport.WriteProblem(w, r, transport.Problem{
				Status: http.StatusBadRequest, Code: transport.CodeIdempotencyKeyRequired,
				Detail: "Every write needs an Idempotency-Key header: a fresh key for each call, the same key only to retry it.",
			})
			return
		}
		ctx, replayed := transport.WithReplayNote(r.Context())
		next.ServeHTTP(&replayWriter{ResponseWriter: w, replayed: replayed}, r.WithContext(ctx))
	})
}

// replayWriter adds the replay header just before the status goes out.
type replayWriter struct {
	http.ResponseWriter
	replayed func() bool
	wrote    bool
}

func (w *replayWriter) WriteHeader(status int) {
	if !w.wrote && w.replayed() {
		w.Header().Set(IdempotentReplayHeader, "true")
	}
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *replayWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

// IdempotentReplayHeader marks an answer replayed from its idempotency key's record (04#2, IK-4).
const IdempotentReplayHeader = "Idempotent-Replay"

// unmatched answers a request no route matches with a 404 or 405 problem (with Allow), instead
// of the mux's plain text, and never with a redirect.
func unmatched(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path.Clean(r.URL.Path) { // the mux would redirect to the clean path
			transport.WriteProblem(w, r, transport.Problem{
				Status: http.StatusNotFound, Code: transport.CodeNotFound, Detail: "No route matches " + r.URL.Path + ".",
			})
			return
		}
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
	case errors.Is(err, ops.ErrRedacted):
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusGone, Code: transport.CodeRedacted,
			Detail: "The file's bytes were redacted by the owner (E-7); its fields remain.",
		})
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
		transport.WriteProblem(w, r, internalProblem)
	}
}

// internalProblem is the answer to anything that is not a refusal: the code and the request id,
// never the error itself (PL-5, S-07 criterion 3).
var internalProblem = transport.Problem{ //nolint:gochecknoglobals // a read-only answer
	Status: http.StatusInternalServerError, Code: transport.CodeInternal,
	Detail: "Something failed inside Ergon; retry with the same idempotency key, or report the request id.",
}

// statusOf maps the refusal codes of 02#16.4 to their HTTP status (04#10); a test walks every
// code the core can return and finds it here.
var statusOf = map[domain.Code]int{ //nolint:gochecknoglobals // a read-only route and status table, never written after init
	domain.CodeValidationFailed:    http.StatusUnprocessableEntity,
	domain.CodeFieldNotWritable:    http.StatusUnprocessableEntity,
	domain.CodeNotFound:            http.StatusNotFound,
	domain.CodeForbidden:           http.StatusForbidden,
	domain.CodeVersionConflict:     http.StatusConflict,
	domain.CodeIdempotencyConflict: http.StatusUnprocessableEntity,
	domain.CodeInvalidTransition:   http.StatusConflict,
	domain.CodeNotReady:            http.StatusConflict,
	domain.CodeNotEligible:         http.StatusConflict,
	domain.CodeTaskHeld:            http.StatusConflict,
	domain.CodeAttemptEnded:        http.StatusConflict,
	domain.CodeActorHeld:           http.StatusConflict,
	domain.CodeEvidenceRequired:    http.StatusUnprocessableEntity,
	domain.CodeOpenChildren:        http.StatusConflict,
	domain.CodeCycle:               http.StatusUnprocessableEntity,
	domain.CodeDuplicate:           http.StatusConflict,
	domain.CodeQuestionClosed:      http.StatusConflict,
	domain.CodeLimitExceeded:       http.StatusUnprocessableEntity,
}

// StatusOf is the HTTP status of a refusal code, and whether the code is mapped.
func StatusOf(code domain.Code) (int, bool) {
	s, ok := statusOf[code]
	return s, ok
}

// refusalProblem is a refusal as its problem document, with the members its code carries (04#10).
// A code without a status is not answered as a guess: it is an internal error.
func refusalProblem(ref *domain.RefusalError) transport.Problem {
	status, ok := statusOf[ref.Code]
	if !ok {
		return internalProblem
	}
	if domain.IsVersionRequired(ref) {
		return transport.Problem{Status: http.StatusPreconditionRequired, Code: transport.CodeVersionRequired, Detail: ref.Detail}
	}
	p := transport.Problem{Status: status, Code: string(ref.Code), Detail: ref.Detail, Extra: map[string]any{}}
	refusalMembers(ref, p.Extra)
	if len(ref.Fields) > 0 {
		errs := make([]map[string]any, 0, len(ref.Fields))
		for _, f := range ref.Fields {
			errs = append(errs, fieldError(f))
		}
		p.Extra["errors"] = errs
	}
	if ref.Code == domain.CodeLimitExceeded && (ref.Limit == domain.LimitFile || ref.Limit == "body") {
		p.Status = http.StatusRequestEntityTooLarge // 04#10: 413 for a body or a file
	}
	return p
}

// refusalMembers adds the members of 04#10's table that the refusal carries.
func refusalMembers(ref *domain.RefusalError, m map[string]any) {
	switch ref.Code { //nolint:exhaustive // the other codes carry no member the core fills yet
	case domain.CodeForbidden:
		m["capability"] = orNull(string(ref.Capability))
	case domain.CodeNotFound:
		m["entity"] = orNull(string(ref.Entity))
		if len(ref.Closest) > 0 {
			m["closest"] = append([]string{}, ref.Closest...)
		}
	case domain.CodeVersionConflict:
		m["current_version"], m["changed_fields"] = ref.Version, append([]string{}, ref.ChangedFields...)
	case domain.CodeInvalidTransition:
		m["status"], m["allowed_operations"] = string(ref.Status), append([]string{}, ref.Allowed...)
	case domain.CodeNotReady:
		m["missing"] = append([]string{}, ref.Missing...)
	case domain.CodeLimitExceeded:
		m["limit"], m["max"] = ref.Limit, ref.Max
	case domain.CodeCycle:
		m["cycle"] = append([]string{}, ref.Cycle...)
	case domain.CodeDuplicate:
		m["existing"] = orNull(ref.Existing)
	default:
		attemptMembers(ref, m)
	}
}

// attemptMembers adds the members of the queue's refusals (04#10, CL-3, CL-9).
func attemptMembers(ref *domain.RefusalError, m map[string]any) {
	switch ref.Code { //nolint:exhaustive // only the queue's codes
	case domain.CodeNotEligible:
		m["not_eligible_because"] = append([]string{}, ref.NotEligibleBecause...)
	case domain.CodeTaskHeld:
		m["holder"], m["attempt"], m["lease_expires_at"] = orNull(ref.Holder), orNull(ref.Attempt), ref.LeaseExpiresAt
	case domain.CodeActorHeld:
		m["held_reason"] = orNull(ref.HeldReason)
	case domain.CodeAttemptEnded:
		m["outcome"], m["ended_by"], m["ended_at"] = orNull(ref.Outcome), orNull(ref.EndedBy), ref.EndedAt
		m["end_note"], m["current_holder"] = ref.EndNote, orNull(ref.CurrentHolder)
	case domain.CodeQuestionClosed:
		m["state"] = orNull(ref.State)
	}
}

func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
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
