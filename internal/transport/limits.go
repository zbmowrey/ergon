package transport

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// Limit is the size and time a route allows (04#11, 05#3). transport enforces them itself, so
// they hold the same under a test server, in the binary and behind the framework's router,
// whose own limits are lifted on the two mounts (SP-2).
type Limit struct {
	// Name is the limit's name in a limit_exceeded problem: "body", or "file" for an upload.
	Name string
	// Body is the most bytes the request body may hold.
	Body int64
	// Timeout ends the request's context, and the reading of its body, after this long.
	Timeout time.Duration
}

// bodyLimit is the name a limit_exceeded problem gives for a request body over its limit.
const bodyLimit = "body"

// The limits of 04#11 (API-16) and 05#3 (MCP-01).
var (
	// LimitJSON is for a JSON body: 2 MiB, 30 seconds.
	LimitJSON = Limit{Name: bodyLimit, Body: domain.BodyJSONMax, Timeout: domain.RequestSeconds * time.Second} //nolint:gochecknoglobals // the documented limits of 04#11 and 05#3: read-only values, a struct cannot be a const
	// LimitBatch is for task.create_batch (phase 2): 8 MiB, 30 seconds.
	LimitBatch = Limit{Name: bodyLimit, Body: domain.BodyBatchMax, Timeout: domain.RequestSeconds * time.Second} //nolint:gochecknoglobals // the documented limits of 04#11 and 05#3: read-only values, a struct cannot be a const
	// LimitUpload is for a file's raw bytes: rule AT-1's 25 MB, 120 seconds.
	LimitUpload = Limit{Name: domain.LimitFile, Body: domain.FileMax, Timeout: domain.UploadSeconds * time.Second} //nolint:gochecknoglobals // the documented limits of 04#11 and 05#3: read-only values, a struct cannot be a const
	// LimitMCP is for one MCP request: the SDK's 4 MiB, and the 10 second deadline of a tool call.
	LimitMCP = Limit{Name: bodyLimit, Body: domain.BodyMCPMax, Timeout: domain.ToolSeconds * time.Second} //nolint:gochecknoglobals // the documented limits of 04#11 and 05#3: read-only values, a struct cannot be a const
)

// Limited applies l to next. A declared length over the limit is refused with 413 before the
// body is read; a body that runs past it fails its read with *http.MaxBytesError, which
// TooLarge recognises (the adapter answers 413). The request's context ends after l.Timeout,
// and so does reading its body, where the connection allows a read deadline.
func Limited(l Limit, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > l.Body {
			WriteProblem(w, r, TooLargeProblem(l))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), l.Timeout)
		defer cancel()
		rc := http.NewResponseController(w)
		// ast-grep-ignore: pl2-clock-port -- the connection's read deadline is kept by the operating system on its own clock; no core time
		if rc.SetReadDeadline(time.Now().Add(l.Timeout)) == nil {
			defer func() { _ = rc.SetReadDeadline(time.Time{}) }()
		}
		r = r.WithContext(ctx)
		r.Body = http.MaxBytesReader(w, r.Body, l.Body)
		next.ServeHTTP(w, r)
	})
}

// TooLarge reports whether err comes from a body that ran past its limit.
func TooLarge(err error) bool {
	var tooLarge *http.MaxBytesError
	return errors.As(err, &tooLarge)
}

// TooLargeProblem is the 413 for a body over l.
func TooLargeProblem(l Limit) Problem {
	return Problem{
		Status: http.StatusRequestEntityTooLarge, Code: CodeLimitExceeded,
		Detail: fmt.Sprintf("The request body is larger than %d bytes.", l.Body),
		Extra:  map[string]any{"limit": l.Name, "max": l.Body},
	}
}
