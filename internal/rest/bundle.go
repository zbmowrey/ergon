package rest

import (
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// markdown is the brief's media type (04#8.1).
const markdown = "text/markdown"

// taskBundle is GET /tasks/{task}/bundle (04#8): the context bundle as JSON, or with format=brief
// as text/markdown, cut to max_bytes in the one order. The format is chosen by the parameter; an
// Accept that excludes the brief's type gets 406 (FX-20).
func (a *api) taskBundle(w http.ResponseWriter, r *http.Request) {
	maxBytes, format, err := transport.ParseBundle(r.URL.Query())
	if p := (*transport.ParamError)(nil); errors.As(err, &p) {
		badParameter(w, r, p.Name, p.Code, p.Name+" "+p.Problem+".")
		return
	}
	if format == transport.FormatBrief && !accepts(r.Header.Get("Accept"), markdown) {
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusNotAcceptable, Code: transport.CodeNotAcceptable,
			Detail: "format=brief answers text/markdown; send an Accept that allows it, or none.",
		})
		return
	}
	c := transport.Caller(r, domain.SurfaceAPI)
	got, err := a.core.ReadBundle(r.Context(), c, ops.TaskBundle{Task: r.PathValue("task"), MaxBytes: maxBytes})
	if err != nil {
		fail(w, r, err)
		return
	}
	if format == transport.FormatJSON {
		writeJSON(w, http.StatusOK, transport.BundleBody(got, domain.SurfaceAPI))
		return
	}
	doc, _ := transport.BriefBody(got, domain.SurfaceAPI)
	w.Header().Set("Content-Type", markdown+"; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(doc)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(doc)) //nolint:gosec // G705: text/markdown with nosniff, never rendered as HTML by a browser (04#8.1)
}

// accepts says an Accept header allows the media type: no header, the type, its type/* or */*.
func accepts(header, mediaType string) bool {
	if strings.TrimSpace(header) == "" {
		return true
	}
	major, _, _ := strings.Cut(mediaType, "/")
	for part := range strings.SplitSeq(header, ",") {
		mt, params, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err == nil && params["q"] != "0" && (mt == mediaType || mt == major+"/*" || mt == "*/*") {
			return true
		}
	}
	return false
}
