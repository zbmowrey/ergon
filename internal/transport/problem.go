package transport

import (
	"encoding/json"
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
	CodeInvalidParameter     = "invalid_parameter"
	CodeInternal             = "internal"
	CodeUnavailable          = "unavailable"
)

// titles are fixed per code (04#10); detail says what to do next.
var titles = map[string]string{
	"validation_failed":      "The input is not valid",
	"forbidden":              "The caller may not do this",
	CodeUnauthenticated:      "No valid bearer token",
	CodeLimitExceeded:        "Over a limit",
	CodeNotFound:             "Not found",
	CodeMethodNotAllowed:     "Method not allowed",
	CodeUnsupportedMediaType: "Unsupported media type",
	CodeInvalidParameter:     "A parameter is not valid",
	CodeInternal:             "Internal error",
	CodeUnavailable:          "Unavailable, try again",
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
	for k, v := range p.Extra {
		body[k] = v
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Del("Content-Length")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(body) // the status is sent; a failed write has no one to tell
}
