package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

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
	server := NewServer(core)
	if cfg.OnTool != nil {
		server.AddReceivingMiddleware(observeTools(cfg.OnTool))
	}
	h := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		DisableLocalhostProtection:   true,
		PropagateRequestCancellation: true,
		MaxRequestBodyBytes:          transport.LimitMCP.Body,
	})
	// The guard has already decided; this hands its answer to the tool handlers the way the
	// SDK passes identity in (RequestExtra.TokenInfo).
	identity := sdkauth.RequireBearerToken(callerInfo, &sdkauth.RequireBearerTokenOptions{AllowMissingExpiration: true})
	return transport.RequestID(transport.Guard(cfg)(
		http.NewCrossOriginProtection().Handler(transport.Limited(transport.LimitMCP, identity(h)))))
}

const (
	extraActor     = "ergon.actor"
	extraScopes    = "ergon.scopes"
	extraCred      = "ergon.credential" //nolint:gosec // G101: a context key's name, not a credential
	extraRequestID = "ergon.request_id"
)

func callerInfo(_ context.Context, _ string, r *http.Request) (*sdkauth.TokenInfo, error) {
	c := transport.Caller(r, domain.SurfaceMCP)
	if c.ActorID == uuid.Nil {
		return nil, sdkauth.ErrInvalidToken
	}
	return &sdkauth.TokenInfo{
		UserID: c.ActorID.String(),
		Extra:  map[string]any{extraActor: c.ActorID, extraScopes: c.Scopes, extraCred: c.Credential, extraRequestID: c.RequestID},
	}, nil
}

// NewServer builds the MCP server with one tool per catalogue operation that offers the mcp
// surface (PL-6, MCP-04). A catalogue operation with no tool, or a tool with no operation, is
// a startup panic, so parity cannot drift past the first test.
func NewServer(core *ops.Core) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "ergon", Version: "0.0.0"}, &sdk.ServerOptions{
		SupportedProtocolVersions: Versions,
	})
	adders := taskTools(core)
	maps.Copy(adders, eventTools(core))
	maps.Copy(adders, actorTools(core))
	maps.Copy(adders, laneTools(core))
	maps.Copy(adders, tagTools(core))
	for _, e := range ops.Catalogue() {
		if !offers(e, domain.SurfaceMCP) {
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
	return server
}

// ToolName is the tool's name for a catalogue operation: task.create is task_create (05#5.1).
func ToolName(op string) string {
	return strings.ReplaceAll(op, ".", "_")
}

func offers(e ops.Entry, s domain.Surface) bool {
	return slices.Contains(e.Surfaces, s)
}

// caller builds the caller record from what the guard let through (01#6 step 1).
func caller(req *sdk.CallToolRequest) domain.Caller {
	c := domain.Caller{Surface: domain.SurfaceMCP}
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return c
	}
	if actor, ok := req.Extra.TokenInfo.Extra[extraActor].(uuid.UUID); ok {
		c.ActorID = actor
	}
	if scopes, ok := req.Extra.TokenInfo.Extra[extraScopes].([]domain.Capability); ok {
		c.Scopes = scopes
	}
	if cred, ok := req.Extra.TokenInfo.Extra[extraCred].(uuid.UUID); ok {
		c.Credential = cred
	}
	if id, ok := req.Extra.TokenInfo.Extra[extraRequestID].(string); ok {
		c.RequestID = id
	}
	if h := req.Extra.Header; h != nil {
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
	te := ToolError{Code: string(ref.Code), Message: ref.Detail}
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
	if ref.Code == domain.CodeLimitExceeded {
		te.Details = map[string]any{"limit": ref.Limit, "max": ref.Max}
	}
	return te
}

// toolError turns err into a tool result with isError (MCP-09): a refusal with its code, a
// key still in flight as idempotency_in_progress (IK-5), a deadline as unavailable, anything else as internal with only the request id.
func toolError(ctx context.Context, c domain.Caller, err error) *sdk.CallToolResult {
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
	text, merr := json.Marshal(te)
	if merr != nil { // a ToolError always encodes; the fallback keeps the result well formed
		text = []byte(`{"code":"internal","message":"The error could not be encoded.","retryable":true}`)
	}
	return &sdk.CallToolResult{IsError: true, StructuredContent: te, Content: []sdk.Content{&sdk.TextContent{Text: string(text)}}}
}
