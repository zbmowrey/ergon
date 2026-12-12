package rest

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
)

// The probe's wire shapes (walking skeleton; deleted with the probe in phase 2). Field names
// are snake_case, times RFC 3339 in UTC with microseconds, nulls sent (04#2).

const timeFormat = "2006-01-02T15:04:05.000000Z07:00"

type probeIn struct {
	Label   string          `json:"label"`
	Tags    []string        `json:"tags"`
	Payload json.RawMessage `json:"payload"`
	Bytes   []byte          `json:"bytes"` // base64, as encoding/json writes []byte
	SeenAt  *time.Time      `json:"seen_at"`
}

type probeOut struct {
	ID        string          `json:"id"`
	Label     string          `json:"label"`
	Tags      []string        `json:"tags"`
	Payload   json.RawMessage `json:"payload"`
	Bytes     []byte          `json:"bytes"`
	CreatedAt string          `json:"created_at"`
	SeenAt    *string         `json:"seen_at"`
}

func toProbeOut(p domain.Probe) probeOut {
	out := probeOut{
		ID: p.ID.String(), Label: p.Label, Tags: p.Tags, Payload: p.Payload, Bytes: p.Bytes,
		CreatedAt: p.CreatedAt.UTC().Format(timeFormat),
	}
	if p.SeenAt != nil {
		s := p.SeenAt.UTC().Format(timeFormat)
		out.SeenAt = &s
	}
	return out
}

type fileOut struct {
	ID        string `json:"id"`
	ProbeID   string `json:"probe_id"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	MediaType string `json:"media_type"`
	CreatedAt string `json:"created_at"`
}

func (a *api) probeWrite(w http.ResponseWriter, r *http.Request) {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusUnsupportedMediaType, Code: transport.CodeUnsupportedMediaType,
			Detail: "Send the body as application/json.",
		})
		return
	}
	var in probeIn
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		if transport.TooLarge(err) {
			fail(w, r, err)
			return
		}
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusBadRequest, Code: transport.CodeInvalidParameter,
			Detail: "The body is not a valid probe: " + err.Error(),
		})
		return
	}
	p, err := a.core.ProbeWrite(r.Context(), transport.Caller(r, domain.SurfaceAPI), domain.ProbeInput{
		Label: in.Label, Tags: in.Tags, Payload: in.Payload, Bytes: in.Bytes, SeenAt: in.SeenAt,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Location", Prefix+"/probes/"+p.ID.String())
	writeJSON(w, http.StatusCreated, toProbeOut(p))
}

func (a *api) probeRead(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "probe")
	if !ok {
		return
	}
	p, err := a.core.ProbeRead(r.Context(), transport.Caller(r, domain.SurfaceAPI), id)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProbeOut(p))
}

// probeUpload takes the raw bytes as the body (04#9, API-14). The Content-Type sent is
// ignored: the type is detected from the bytes.
func (a *api) probeUpload(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "probe")
	if !ok {
		return
	}
	f, err := a.core.ProbeUpload(r.Context(), transport.Caller(r, domain.SurfaceAPI), domain.ProbeUploadInput{
		ProbeID: id, Declared: r.ContentLength, Body: r.Body,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Location", Prefix+"/probe-files/"+f.ID.String()+"/content")
	writeJSON(w, http.StatusCreated, fileOut{
		ID: f.ID.String(), ProbeID: f.ProbeID.String(), Size: f.Size, SHA256: sha256Hex(f.SHA256),
		MediaType: f.MediaType, CreatedAt: f.CreatedAt.UTC().Format(timeFormat),
	})
}

// probeDownload streams the bytes with the headers of 04#9; a probe file is always sent as an
// attachment.
func (a *api) probeDownload(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "file")
	if !ok {
		return
	}
	d, err := a.core.ProbeDownload(r.Context(), transport.Caller(r, domain.SurfaceAPI), id)
	if err != nil {
		fail(w, r, err)
		return
	}
	defer func() { _ = d.Body.Close() }()
	h := w.Header()
	h.Set("Content-Type", d.File.MediaType)
	h.Set("Content-Length", strconv.FormatInt(d.File.Size, 10))
	h.Set("ETag", `"`+sha256Hex(d.File.SHA256)+`"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("Content-Disposition", "attachment")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	n, err := io.Copy(w, d.Body)
	if err != nil || n != d.File.Size {
		// The status is sent; the client sees a short body against Content-Length.
		slog.ErrorContext(r.Context(), "rest: download cut short", "request_id", transport.RequestIDFrom(r.Context()),
			"file", id.String(), "sent", n, "size", d.File.Size, "error", err)
	}
}

// pathID reads a UUID path parameter; one that is not a UUID names nothing, so it is a 404.
func pathID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		transport.WriteProblem(w, r, transport.Problem{
			Status: http.StatusNotFound, Code: transport.CodeNotFound, Detail: "No " + name + " has the id " + strconv.Quote(r.PathValue(name)) + ".",
		})
		return uuid.Nil, false
	}
	return id, true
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
