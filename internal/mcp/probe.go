package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The probe's tools (walking skeleton; deleted with the probe in phase 2).

// ProbeWriteInput is probe_write's arguments.
type ProbeWriteInput struct {
	Label   string   `json:"label" jsonschema:"1 to 200 characters"`
	Tags    []string `json:"tags,omitempty" jsonschema:"at most 20 tags of 1 to 64 characters"`
	Payload any      `json:"payload,omitempty" jsonschema:"any JSON value"`
	Bytes   string   `json:"bytes,omitempty" jsonschema:"base64, at most 64 KiB decoded"`
	SeenAt  string   `json:"seen_at,omitempty" jsonschema:"RFC 3339 time"`
}

// ProbeReadInput is probe_read's arguments.
type ProbeReadInput struct {
	ID string `json:"id" jsonschema:"the probe's id"`
}

// Probe is a probe row as the tools return it.
type Probe struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Tags      []string `json:"tags"`
	Payload   any      `json:"payload"`
	Bytes     string   `json:"bytes"`
	CreatedAt string   `json:"created_at"`
	SeenAt    *string  `json:"seen_at"`
}

func toProbe(p domain.Probe) Probe {
	var payload any
	_ = json.Unmarshal(p.Payload, &payload) // the store holds valid JSON
	out := Probe{
		ID: p.ID.String(), Label: p.Label, Tags: p.Tags, Payload: payload,
		Bytes: base64.StdEncoding.EncodeToString(p.Bytes), CreatedAt: formatTime(p.CreatedAt),
	}
	if p.SeenAt != nil {
		s := formatTime(*p.SeenAt)
		out.SeenAt = &s
	}
	return out
}

func invalid(field, problem string) error {
	return &domain.RefusalError{
		Code: domain.CodeValidationFailed, Detail: "the arguments are not valid",
		Fields: []domain.FieldProblem{{Field: field, Problem: problem}},
	}
}

func tools(core *ops.Core) map[string]func(*sdk.Server, ops.Entry) {
	return map[string]func(*sdk.Server, ops.Entry){
		ops.OpProbeWrite: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{Name: ToolName(e.Name), Description: e.Summary},
				func(ctx context.Context, req *sdk.CallToolRequest, in ProbeWriteInput) (*sdk.CallToolResult, Probe, error) {
					c := caller(req)
					pin, err := probeInput(in)
					if err != nil {
						return toolError(ctx, c, err), Probe{}, nil
					}
					p, err := core.ProbeWrite(ctx, c, pin)
					if err != nil {
						return toolError(ctx, c, err), Probe{}, nil
					}
					return nil, toProbe(p), nil
				})
		},
		ops.OpProbeRead: func(s *sdk.Server, e ops.Entry) {
			sdk.AddTool(s, &sdk.Tool{Name: ToolName(e.Name), Description: e.Summary, Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}},
				func(ctx context.Context, req *sdk.CallToolRequest, in ProbeReadInput) (*sdk.CallToolResult, Probe, error) {
					c := caller(req)
					id, err := uuid.Parse(in.ID)
					if err != nil {
						return toolError(ctx, c, &domain.RefusalError{Code: domain.CodeNotFound, Detail: "no probe " + in.ID}), Probe{}, nil //nolint:nilerr // a malformed id is a not_found tool result, not a protocol error (MCP-09)
					}
					p, err := core.ProbeRead(ctx, c, id)
					if err != nil {
						return toolError(ctx, c, err), Probe{}, nil
					}
					return nil, toProbe(p), nil
				})
		},
	}
}

func probeInput(in ProbeWriteInput) (domain.ProbeInput, error) {
	out := domain.ProbeInput{Label: in.Label, Tags: in.Tags}
	if in.Payload != nil {
		b, err := json.Marshal(in.Payload)
		if err != nil {
			return out, invalid("payload", "is not a JSON value")
		}
		out.Payload = b
	}
	if in.Bytes != "" {
		b, err := base64.StdEncoding.DecodeString(in.Bytes)
		if err != nil {
			return out, invalid("bytes", "is not base64")
		}
		out.Bytes = b
	}
	if in.SeenAt != "" {
		t, err := time.Parse(time.RFC3339Nano, in.SeenAt)
		if err != nil {
			return out, invalid("seen_at", "is not an RFC 3339 time")
		}
		out.SeenAt = &t
	}
	return out, nil
}
