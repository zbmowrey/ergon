package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// AttachmentDownloadInput is attachment_download's arguments (05#10.2): offset and length are a
// text file's, in bytes.
type AttachmentDownloadInput struct {
	Attachment string `json:"attachment"`
	Offset     *int64 `json:"offset,omitempty"`
	Length     *int64 `json:"length,omitempty"`
}

// AttachmentDownloaded is attachment_download's structured answer: the file, which bytes were
// read of how many, and the text when it is a text file.
type AttachmentDownloaded struct {
	Attachment map[string]any `json:"attachment"`
	Offset     int64          `json:"offset"`
	Length     int64          `json:"length"`
	TotalBytes int64          `json:"total_bytes"`
	Text       *string        `json:"text,omitempty"`
}

// uriAttachments is where a file's bytes are named (05#11).
const uriAttachments = "ergon://attachments/"

// attachmentDownload is attachment_download's handler: the one tool whose content is more than its
// JSON (MCP-07's exception): other bytes come as an embedded resource.
func attachmentDownload(core *ops.Core) handler[AttachmentDownloadInput, AttachmentDownloaded] {
	return func(ctx context.Context, req *sdk.CallToolRequest, in AttachmentDownloadInput) (*sdk.CallToolResult, AttachmentDownloaded, error) {
		c := caller(req)
		out, blob, err := fetchFile(ctx, core, c, in)
		if err != nil {
			return toolError(ctx, c, err), AttachmentDownloaded{}, nil
		}
		b, err := json.Marshal(out)
		if err != nil {
			return nil, AttachmentDownloaded{}, errors.Join(errors.New("mcp: a result did not encode"), err)
		}
		res := &sdk.CallToolResult{StructuredContent: json.RawMessage(b), Content: []sdk.Content{&sdk.TextContent{Text: string(b)}}}
		if out.Text == nil {
			res.Content = append(res.Content, &sdk.EmbeddedResource{Resource: blob})
		}
		return res, AttachmentDownloaded{}, nil
	}
}

// fetchFile reads what one call carries of a file (05#10.2), as its answer and as a resource: a
// text file's slice, at most MCPTextMax bytes, ending on a whole character; or other bytes, whole,
// up to MCPBytesMax. A larger file is refused, naming REST's route.
func fetchFile(ctx context.Context, core *ops.Core, c domain.Caller, in AttachmentDownloadInput) (AttachmentDownloaded, *sdk.ResourceContents, error) {
	got, err := core.DownloadAttachment(ctx, c, in.Attachment)
	if errors.Is(err, ops.ErrRedacted) {
		return AttachmentDownloaded{}, nil, &domain.RefusalError{Code: domain.CodeNotFound, Entity: domain.EntityAttachment, Detail: "the file's bytes were redacted by the owner (E-7)"}
	}
	if err != nil {
		return AttachmentDownloaded{}, nil, err
	}
	defer got.Body.Close() //nolint:errcheck // a reader of chunk rows: closing it frees nothing that can fail
	a := got.Attachment
	out := AttachmentDownloaded{Attachment: transport.Compact(transport.AttachmentJSON(a)), TotalBytes: *a.SizeBytes}
	if !transport.TextFile(*a.MediaType) {
		if in.Offset != nil || in.Length != nil {
			return out, nil, invalid("offset", domain.FieldNotAllowed, "offset and length are for a text file; this one is "+*a.MediaType)
		}
		if out.TotalBytes > domain.MCPBytesMax {
			return out, nil, tooLargeToFetch(a)
		}
		b, rerr := io.ReadAll(io.LimitReader(got.Body, domain.MCPBytesMax))
		out.Length = int64(len(b))
		return out, &sdk.ResourceContents{URI: uriAttachments + a.ID.String(), MIMEType: *a.MediaType, Blob: b}, rerr
	}
	out.Offset, out.Length = valueOr(in.Offset, 0), valueOr(in.Length, domain.MCPTextMax)
	switch {
	case out.Offset < 0 || out.Offset > out.TotalBytes:
		return out, nil, invalid("offset", domain.FieldOutOfRange, fmt.Sprintf("must be from 0 to the file's %d bytes", out.TotalBytes))
	case out.Length < 1 || out.Length > domain.MCPTextMax:
		return out, nil, invalid("length", domain.FieldOutOfRange, fmt.Sprintf("must be from 1 to %d", domain.MCPTextMax))
	}
	if _, err = io.CopyN(io.Discard, got.Body, out.Offset); err != nil {
		return out, nil, err
	}
	b, err := io.ReadAll(io.LimitReader(got.Body, out.Length))
	if out.Offset+int64(len(b)) < out.TotalBytes {
		b = wholeRunes(b)
	}
	out.Length, out.Text = int64(len(b)), new(string(b))
	return out, &sdk.ResourceContents{URI: uriAttachments + a.ID.String(), MIMEType: *a.MediaType, Text: *out.Text}, err
}

func valueOr(v *int64, otherwise int64) int64 {
	if v == nil {
		return otherwise
	}
	return *v
}

// wholeRunes is b without a character cut off at its end, so the next call starts on it.
func wholeRunes(b []byte) []byte {
	for i := len(b) - 1; i >= max(0, len(b)-utf8.UTFMax); i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				return b[:i]
			}
			break
		}
	}
	return b
}

// tooLargeToFetch is the refusal of bytes MCP does not carry, naming REST's download (05#10.2).
func tooLargeToFetch(a domain.Attachment) error {
	return &domain.RefusalError{
		Code: domain.CodeLimitExceeded, Limit: "content", Max: domain.MCPBytesMax,
		Detail: fmt.Sprintf("MCP carries a file that is not text up to %d bytes; this one has %d: fetch it over REST, GET /api/v1/attachments/%s/content", domain.MCPBytesMax, *a.SizeBytes, a.ID),
	}
}
