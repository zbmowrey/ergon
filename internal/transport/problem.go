package transport

import (
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
)

// The API's own problem codes (04#10) that transport answers; the refusal codes of 02#16.4 are
// domain.Code values.
const (
	CodeUnauthenticated      = "unauthenticated"
	CodeLimitExceeded        = "limit_exceeded"
	CodeNotFound             = "not_found"
	CodeMethodNotAllowed     = "method_not_allowed"
	CodeUnsupportedMediaType = "unsupported_media_type"
	CodeNotAcceptable        = "not_acceptable"
	CodeInvalidParameter     = "invalid_parameter"
	CodeInternal             = "internal"
	CodeUnavailable          = "unavailable"
	// CodeIdempotencyInProgress answers a write whose key a running call holds (IK-5).
	CodeIdempotencyInProgress = "idempotency_in_progress"
	// CodeVersionRequired answers a write that must say which version it was based on and did not
	// (04#5): the core's field problem on expected_version (W2-22a).
	CodeVersionRequired = "version_required"
	// CodeIdempotencyKeyRequired answers a write sent without an Idempotency-Key (IK-1, IK-1a).
	CodeIdempotencyKeyRequired = "idempotency_key_required"
	// CodeRedacted answers the download of a file whose bytes a redaction destroyed (04#9, E-7).
	CodeRedacted = "redacted"
)

// titles are fixed per code (04#10); detail says what to do next.
var titles = map[string]string{ //nolint:gochecknoglobals // a read-only table of problem titles (04#10)
	"validation_failed":       "The input is not valid",
	"field_not_writable":      "A field may not be written by this caller",
	CodeNotFound:              "Not found",
	"forbidden":               "The caller may not do this",
	"version_conflict":        "The task changed since the version you sent",
	"idempotency_conflict":    "The idempotency key was used for another call",
	"invalid_transition":      "The state machine does not allow this",
	"not_ready":               "The task is not ready",
	"not_eligible":            "The task cannot be claimed",
	"task_held":               "Someone holds the task",
	"attempt_ended":           "The attempt is over",
	"actor_held":              "The holder is on hold",
	"evidence_required":       "Done needs evidence",
	"open_children":           "The task has open children",
	"cycle":                   "That would make a loop",
	"duplicate":               "The row already exists",
	"question_closed":         "The question is closed",
	CodeLimitExceeded:         "Over a limit",
	CodeUnauthenticated:       "No valid bearer token",
	CodeMethodNotAllowed:      "Method not allowed",
	CodeUnsupportedMediaType:  "Unsupported media type",
	CodeInvalidParameter:      "A parameter is not valid",
	CodeInternal:              "Internal error",
	CodeUnavailable:           "Unavailable, try again",
	CodeIdempotencyInProgress: "A call with this idempotency key is still running",
	CodeVersionRequired:       "Send the version you read as expected_version",
	CodeRateLimited:           "Too many calls; wait and send it again",

	CodeIdempotencyKeyRequired: "Send an Idempotency-Key with every write",
	CodeRedacted:               "The content was redacted",
}

// Title is the fixed title of a problem code, and whether the code has one (04#10).
func Title(code string) (string, bool) {
	t, ok := titles[code]
	return t, ok
}

// Problem is an RFC 9457 problem document (04#10, API-15).
type Problem struct {
	Status int
	Code   string
	Detail string
	// Extra holds the code's extra members, such as limit and max.
	Extra map[string]any
}

// WriteProblem renders p as application/problem+json, with the request id. Every error REST
// and transport send goes through it, so they all have one shape.
func WriteProblem(w http.ResponseWriter, r *http.Request, p Problem) {
	body := map[string]any{
		"type":       "urn:ergon:problem:" + p.Code,
		"title":      titles[p.Code],
		"status":     p.Status,
		"detail":     p.Detail,
		"instance":   r.URL.Path,
		"code":       p.Code,
		"request_id": RequestIDFrom(r.Context()),
	}
	maps.Copy(body, p.Extra)
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Del("Content-Length")
	w.WriteHeader(p.Status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.DebugContext(r.Context(), "transport: problem body not written", "error", err) // the status is sent; no one to tell
	}
}
