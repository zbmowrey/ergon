package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// Path is where the MCP endpoint lives (MCP-01).
const Path = "/mcp"

// Versions are the protocol versions served (MCP-02): the current one, and the last one with
// the initialize handshake. Older ones are refused.
var Versions = []string{"2026-07-28", "2025-11-25"} //nolint:gochecknoglobals // a read-only list of protocol versions; a slice cannot be a const

// New returns the MCP adapter (01#4): one stateless Streamable HTTP endpoint with JSON
// responses (MCP-01). Wrapping, outermost first (05#3): request id, the bearer guard,
// cross-origin protection, transport's limits, the SDK's handler.
//
// The SDK's localhost protection is off: behind the TLS proxy every request arrives on
// loopback with the instance's name, so it would refuse them all; the host check of every
// route and the bearer guard stand in its place (05#3), and A3 is run through the proxy in
// W1-17.
func New(core *ops.Core, cfg transport.Config) http.Handler {
	return newLimited(core, cfg, transport.LimitMCP)
}

// answerGrace is how long the HTTP request outlives the call it carries. Once the request's own
// context ends the SDK writes nothing, and the caller gets an empty 200; the grace is the time to
// say that the call ran out of time (MCP-09).
const answerGrace = 5 * time.Second

// newLimited is New with the limit of one call: its body, and the deadline of its work.
func newLimited(core *ops.Core, cfg transport.Config, limit transport.Limit) http.Handler {
	limit.Timeout += answerGrace
	server := NewServer(core, cfg.AppURL)
	server.AddReceivingMiddleware(listTools(core))
	server.AddReceivingMiddleware(storableArgs()) // first, so that rates and observers see it
	server.AddReceivingMiddleware(endInTime())
	if cfg.Rates != nil {
		server.AddReceivingMiddleware(rateTools(cfg.Rates))
	}
	server.AddReceivingMiddleware(recoverCalls()) // around all but the observer, which counts a panic as an error
	if cfg.OnTool != nil {
		server.AddReceivingMiddleware(observeTools(cfg.OnTool))
	}
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		DisableLocalhostProtection:   true,
		PropagateRequestCancellation: true,
		MaxRequestBodyBytes:          limit.Body,
	})
	// The guard has already decided; this hands its answer to the tool handlers the way the
	// SDK passes identity in (RequestExtra.TokenInfo).
	identity := sdkauth.RequireBearerToken(callerInfo, &sdkauth.RequireBearerTokenOptions{AllowMissingExpiration: true})
	return transport.RequestID(transport.Guard(cfg)(
		http.NewCrossOriginProtection().Handler(transport.Limited(limit, identity(h)))))
}

const (
	extraActor     = "ergon.actor"
	extraScopes    = "ergon.scopes"
	extraCred      = "ergon.credential" //nolint:gosec // G101: a context key's name, not a credential
	extraRequestID = "ergon.request_id"
	extraBody      = "ergon.body"
	extraDeadline  = "ergon.deadline"
)

func callerInfo(_ context.Context, _ string, r *http.Request) (*sdkauth.TokenInfo, error) {
	c := transport.Caller(r, domain.SurfaceMCP)
	if c.ActorID == uuid.Nil {
		return nil, sdkauth.ErrInvalidToken
	}
	extra := map[string]any{extraActor: c.ActorID, extraScopes: c.Scopes, extraCred: c.Credential, extraRequestID: c.RequestID, extraBody: keepBody(r)}
	if ends, ok := r.Context().Deadline(); ok {
		extra[extraDeadline] = ends.Add(-answerGrace)
	}
	return &sdkauth.TokenInfo{UserID: c.ActorID.String(), Extra: extra}, nil
}

// endInTime ends a call's work at its deadline, answerGrace before the HTTP request's own, so that
// the refusal still reaches the caller. It holds for each protocol version: the SDK passes the
// request's context on only from 2026-07-28.
func endInTime() sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if x := req.GetExtra(); x != nil && x.TokenInfo != nil {
				if ends, ok := x.TokenInfo.Extra[extraDeadline].(time.Time); ok {
					var cancel context.CancelFunc
					ctx, cancel = context.WithDeadline(ctx, ends)
					defer cancel()
				}
			}
			return next(ctx, method, req)
		}
	}
}

// keepBody is a copy of r's body, filled as the SDK reads it: the SDK decodes a prompt's arguments
// before any of Ergon's code, and decoding turns half of a surrogate pair into U+FFFD (ERG-1794).
func keepBody(r *http.Request) *bytes.Buffer {
	var written bytes.Buffer
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.TeeReader(r.Body, &written), r.Body}
	return &written
}

// NewServer builds the MCP server with one tool per catalogue operation that offers the mcp
// surface (PL-6, MCP-04). A catalogue operation with no tool, or a tool with no operation, is
// a startup panic, so parity cannot drift past the first test.
func NewServer(core *ops.Core, appURL string) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "ergon", Version: "0.0.0"}, &sdk.ServerOptions{
		SupportedProtocolVersions: Versions,
	})
	adders := taskTools(core, appURL)
	maps.Copy(adders, eventTools(core))
	maps.Copy(adders, actorTools(core))
	maps.Copy(adders, laneTools(core))
	maps.Copy(adders, metaTools(core))
	maps.Copy(adders, tagTools(core))
	maps.Copy(adders, attachmentTools(core))
	maps.Copy(adders, attachmentReadTools(core))
	maps.Copy(adders, taskListTools(core))
	maps.Copy(adders, searchTools(core))
	maps.Copy(adders, queueTools(core))
	maps.Copy(adders, flowTools(core))
	maps.Copy(adders, bundleTools(core))
	maps.Copy(adders, linkTools(core))
	maps.Copy(adders, taskTagTools(core))
	maps.Copy(adders, dropTools(core))
	maps.Copy(adders, moveTools(core))
	maps.Copy(adders, placeTools(core))
	maps.Copy(adders, commentTools(core))
	maps.Copy(adders, questionTools(core))
	for _, e := range ops.Catalogue() {
		if !onMCP(e) {
			continue
		}
		add, ok := adders[e.Name]
		if !ok {
			panic("mcp: catalogue operation " + e.Name + " offers mcp and has no tool")
		}
		add(server, e)
		delete(adders, e.Name)
	}
	for name := range adders {
		panic("mcp: tool for " + name + ", which the catalogue does not offer on mcp")
	}
	addResources(server, core, appURL)
	addPrompts(server, core)
	return server
}

// ToolName is the tool's name for a catalogue operation: task.create is task_create (05#5.1).
func ToolName(op string) string {
	return transport.ToolName(op)
}

func onMCP(e ops.Entry) bool {
	return slices.Contains(e.Surfaces, domain.SurfaceMCP)
}

// caller builds the caller record of a tool call from what the guard let through (01#6 step 1).
func caller(req *sdk.CallToolRequest) domain.Caller {
	return callerOf(req.Extra)
}

// callerOf builds the caller record of any request from what the guard let through.
func callerOf(x *sdk.RequestExtra) domain.Caller {
	c := domain.Caller{Surface: domain.SurfaceMCP}
	if x == nil || x.TokenInfo == nil {
		return c
	}
	if actor, ok := x.TokenInfo.Extra[extraActor].(uuid.UUID); ok {
		c.ActorID = actor
	}
	if scopes, ok := x.TokenInfo.Extra[extraScopes].([]domain.Capability); ok {
		c.Scopes = scopes
	}
	if cred, ok := x.TokenInfo.Extra[extraCred].(uuid.UUID); ok {
		c.Credential = cred
	}
	if id, ok := x.TokenInfo.Extra[extraRequestID].(string); ok {
		c.RequestID = id
	}
	if h := x.Header; h != nil {
		c.IdempotencyKey = h.Get("Idempotency-Key")
		c.SessionRef, c.WorkerLabel = h.Get(transport.SessionRefHeader), h.Get(transport.WorkerLabelHeader)
	}
	return c
}

// invalid is the validation_failed refusal of one argument the adapter could not read.
func invalid(field string, code domain.FieldCode, problem string) error {
	return &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: "the arguments are not valid",
		Fields: []domain.FieldProblem{{Field: field, Code: code, Problem: problem}},
	}
}

// ToolError is a refusal or failure as the model sees it (MCP-09).
type ToolError struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

// refusalToolError is the tool error a refusal becomes: its code and detail, with the fields
// or the limit it names.
func refusalToolError(ref *domain.RefusalError) ToolError {
	retry, ok := retryable[ref.Code]
	if !ok { // a code with no row is not answered as a guess
		return ToolError{Code: transport.CodeInternal, Retryable: true, Message: "Something failed inside Ergon; retry with the same idempotency key."}
	}
	if ref.Code == domain.CodeVersionConflict && ref.Version == 0 {
		return ToolError{Code: string(ref.Code), Message: ref.Detail, Retryable: false}
	}
	te := ToolError{Code: string(ref.Code), Message: ref.Detail, Retryable: retry, Details: refusalDetails(ref)}
	if len(ref.Fields) > 0 {
		fields := make([]map[string]any, 0, len(ref.Fields))
		for _, f := range ref.Fields {
			field := map[string]any{"field": f.Field, "code": string(f.Code), "problem": f.Problem}
			if f.Max != 0 {
				field["max"] = f.Max
			}
			fields = append(fields, field)
		}
		te.Details = map[string]any{"fields": fields}
	}
	return te
}

// retryable is 05#13's table: whether a refusal is worth calling again (after a re-read, or
// later); a test walks every code the core can return and finds it here.
var retryable = map[domain.Code]bool{ //nolint:gochecknoglobals // a read-only table of 05#13
	domain.CodeValidationFailed: false, domain.CodeFieldNotWritable: false, domain.CodeNotFound: false,
	domain.CodeForbidden: false, domain.CodeVersionConflict: true, domain.CodeIdempotencyConflict: false,
	domain.CodeInvalidTransition: false, domain.CodeNotReady: false, domain.CodeNotEligible: true,
	domain.CodeTaskHeld: true, domain.CodeAttemptEnded: false, domain.CodeActorHeld: true,
	domain.CodeEvidenceRequired: false, domain.CodeOpenChildren: false, domain.CodeCycle: false,
	domain.CodeDuplicate: false, domain.CodeQuestionClosed: false, domain.CodeLimitExceeded: false,
}

// Retryable is whether a refusal code is retryable over MCP, and whether the code is mapped.
func Retryable(code domain.Code) (retry, ok bool) {
	retry, ok = retryable[code]
	return retry, ok
}

// refusalDetails is what 05#13 says a code's details carry, as far as the core fills it.
func refusalDetails(ref *domain.RefusalError) map[string]any {
	switch ref.Code { //nolint:exhaustive // the other codes carry no detail the core fills yet
	case domain.CodeForbidden:
		return map[string]any{"capability": ref.Capability}
	case domain.CodeNotFound:
		if len(ref.Closest) > 0 {
			return map[string]any{"entity": ref.Entity, "closest": append([]string{}, ref.Closest...)}
		}
		return map[string]any{"entity": ref.Entity}
	case domain.CodeVersionConflict:
		return map[string]any{"version": ref.Version, "changed_fields": append([]string{}, ref.ChangedFields...)}
	case domain.CodeInvalidTransition:
		allowed := make([]string, 0, len(ref.Allowed))
		for _, op := range ref.Allowed {
			allowed = append(allowed, ToolName(op))
		}
		return map[string]any{"status": ref.Status, "allowed": allowed}
	case domain.CodeNotReady:
		return map[string]any{"missing": ref.Missing}
	case domain.CodeLimitExceeded:
		return map[string]any{"limit": ref.Limit, "max": ref.Max}
	case domain.CodeCycle:
		return map[string]any{"cycle": append([]string{}, ref.Cycle...)}
	case domain.CodeDuplicate:
		return map[string]any{"existing": ref.Existing}
	}
	return attemptDetails(ref)
}

// attemptDetails is what the queue's refusals carry (05#13, CL-3, CL-9).
func attemptDetails(ref *domain.RefusalError) map[string]any {
	switch ref.Code { //nolint:exhaustive // only the queue's codes
	case domain.CodeNotEligible:
		return map[string]any{"not_eligible_because": append([]string{}, ref.NotEligibleBecause...)}
	case domain.CodeTaskHeld:
		return map[string]any{"holder": ref.Holder, "attempt": ref.Attempt, "lease_expires_at": ref.LeaseExpiresAt}
	case domain.CodeActorHeld:
		return map[string]any{"held_reason": ref.HeldReason}
	case domain.CodeAttemptEnded:
		return map[string]any{
			"outcome": ref.Outcome, "ended_by": ref.EndedBy, "ended_at": ref.EndedAt, "end_note": ref.EndNote, "current_holder": ref.CurrentHolder,
		}
	case domain.CodeQuestionClosed:
		return map[string]any{"state": ref.State}
	}
	return nil
}

// toolError turns err into a tool result with isError (MCP-09): a refusal with its code, a
// key still in flight as idempotency_in_progress (IK-5), a deadline as unavailable, anything else as internal with only the request id.
func toolError(ctx context.Context, c domain.Caller, err error) *sdk.CallToolResult {
	te := toolErrorOf(ctx, c, err)
	text, _ := json.Marshal(te) //nolint:errchkjson // a ToolError is strings and plain maps, which always encode
	return &sdk.CallToolResult{IsError: true, StructuredContent: te, Content: []sdk.Content{&sdk.TextContent{Text: string(text)}}}
}

// toolErrorOf is the ToolError that answers err (MCP-09): a refusal by its code, else unavailable
// or internal.
func toolErrorOf(ctx context.Context, c domain.Caller, err error) ToolError {
	te := ToolError{
		Code: "internal", Retryable: true, Message: "Something failed inside Ergon; retry with the same idempotency key.",
		Details: map[string]any{"request_id": c.RequestID},
	}
	ref, refused := domain.RefusalOf(err)
	switch {
	case refused:
		te = refusalToolError(ref)
	case errors.Is(err, ops.ErrIdempotencyInFlight):
		te = ToolError{
			Code: transport.CodeIdempotencyInProgress, Retryable: true,
			Message: "A call with this idempotency key is still running; call again with the same key shortly.",
		}
	case errors.Is(err, context.DeadlineExceeded):
		te = ToolError{
			Code: "unavailable", Retryable: true, Message: "The call ran out of time and was rolled back; retry it with the same idempotency key.",
			Details: map[string]any{"request_id": c.RequestID},
		}
	default:
		slog.ErrorContext(ctx, "mcp: internal error", "error", err) // request_id comes from the context (W1-16b)
	}
	return te
}
