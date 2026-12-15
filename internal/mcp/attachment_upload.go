package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// uploadArgs are attachment_upload's arguments: exactly one of text and content_base64.
type uploadArgs struct {
	Task        string  `json:"task"`
	FileName    string  `json:"file_name"`
	Text        *string `json:"text"`
	Base64      *string `json:"content_base64"`
	Role        *string `json:"role"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Reason      *string `json:"reason"`
}

// restUpload is where a file too large for MCP goes (05#10.1).
const restUpload = "POST /api/v1/tasks/{task}/attachments/upload, up to 25 MB"

// decodeUpload reads the arguments by name and the file from text or content_base64, within
// MCP's limits (05#10.1); a larger file is refused with where to send it.
func decodeUpload(args map[string]any) (ops.AttachmentUpload, error) {
	b, _ := json.Marshal(args) //nolint:errchkjson // the tool's arguments came as JSON
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var a uploadArgs
	if err := d.Decode(&a); err != nil {
		return ops.AttachmentUpload{}, invalid("arguments", domain.FieldWrongType, "must be attachment_upload's, each of its type: "+err.Error())
	}
	var body []byte
	switch {
	case (a.Text == nil) == (a.Base64 == nil):
		return ops.AttachmentUpload{}, invalid("text", domain.FieldRequired, "send exactly one of text or content_base64")
	case a.Text != nil && len(*a.Text) > domain.MCPTextMax:
		return ops.AttachmentUpload{}, tooLargeForMCP("text", domain.MCPTextMax)
	case a.Text != nil:
		body = []byte(*a.Text)
	default:
		decoded, err := base64.StdEncoding.DecodeString(*a.Base64)
		if err != nil {
			return ops.AttachmentUpload{}, invalid("content_base64", domain.FieldMalformed, "is not standard base64")
		}
		if len(decoded) > domain.MCPBytesMax {
			return ops.AttachmentUpload{}, tooLargeForMCP("content_base64", domain.MCPBytesMax)
		}
		body = decoded
	}
	return ops.AttachmentUpload{
		Task: a.Task, Reason: a.Reason, Body: bytes.NewReader(body),
		File: domain.FileInput{FileName: a.FileName, Role: a.Role, Title: a.Title, Description: a.Description, Size: int64(len(body))},
	}, nil
}

// tooLargeForMCP is the refusal of a file MCP does not carry, naming REST's upload (05#10.1).
func tooLargeForMCP(field string, most int64) error {
	return &domain.RefusalError{
		Code: domain.CodeLimitExceeded, Limit: field, Max: most,
		Detail: fmt.Sprintf("MCP carries %s of at most %d bytes; upload a larger file over REST: %s", field, most, restUpload),
	}
}
