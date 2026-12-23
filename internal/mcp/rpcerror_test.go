package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
)

// TestRefusalsOutsideAToolCallAreJSONRPCErrors: W3-11b. A protocol error passes through; not_found
// on a resource is "Resource not found"; another refusal is invalid params carrying the ToolError;
// anything else is an internal error that names no cause.
func TestRefusalsOutsideAToolCallAreJSONRPCErrors(t *testing.T) {
	t.Parallel()
	ctx, c := context.Background(), domain.Caller{RequestID: "req-1"}
	notFound := sdk.ResourceNotFoundError("ergon://x")
	if got := mcp.RPCError(ctx, c, "", notFound); !errors.Is(got, notFound) {
		t.Errorf("a protocol error: %v", got)
	}
	for _, x := range []struct {
		uri      string
		err      error
		code     int64
		message  string
		toolCode string
	}{
		{"ergon://tasks/ERG-9", &domain.RefusalError{Code: domain.CodeNotFound, Detail: "no task ERG-9"}, jsonrpc.CodeInvalidParams, "Resource not found", ""},
		{"", &domain.RefusalError{Code: domain.CodeForbidden, Detail: "needs produce"}, jsonrpc.CodeInvalidParams, "forbidden: needs produce", "forbidden"},
		{"", errors.New("disk on fire"), jsonrpc.CodeInternalError, "internal: ", "internal"},
	} {
		var wire *jsonrpc.Error
		if !errors.As(mcp.RPCError(ctx, c, x.uri, x.err), &wire) || wire.Code != x.code || !strings.HasPrefix(wire.Message, x.message) {
			t.Errorf("%v: %+v", x.err, wire)
			continue
		}
		var te mcp.ToolError
		if x.toolCode != "" && (json.Unmarshal(wire.Data, &te) != nil || te.Code != x.toolCode) {
			t.Errorf("%v: data %s", x.err, wire.Data)
		}
		if strings.Contains(wire.Message+string(wire.Data), "disk") {
			t.Errorf("the error names its cause: %+v", wire)
		}
	}
}

// TestPromptAndResourceEdges: a task name holding a slash is no resource; a required argument of
// blanks is refused; words past the prompt's 32 KB are refused; a failure reading the caller's capabilities is
// internal and names no cause (05#11, 05#12).
func TestPromptAndResourceEdges(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	for _, uri := range []string{"ergon://tasks/ERG-1%2Fx", "ergon://tasks/ERG-1%2Fx/bundle"} {
		var wire *jsonrpc.Error
		if _, rerr := readJSON(t, cs, uri); !errors.As(rerr, &wire) || wire.Message != "Resource not found" {
			t.Errorf("%s: %v", uri, rerr)
		}
	}
	if _, perr := promptText(t, cs, "file_task", map[string]string{"words": "  "}); perr == nil || !strings.Contains(perr.Error(), "validation_failed") {
		t.Errorf("blank words: %v", perr)
	}
	if text, perr := promptText(t, cs, "file_task", map[string]string{"words": strings.Repeat("é", 20<<10)}); perr == nil {
		t.Errorf("a request too long to keep verbatim is taken, as %d bytes", len(text))
	}
	broken, _, err := connect(t, "t", func(p *ops.Ports) { p.Actors = leakyActors{p.Actors} })
	if err != nil {
		t.Fatal(err)
	}
	var wire *jsonrpc.Error
	_, err = promptText(t, broken, "brief", map[string]string{"task": "ERG-1"})
	if !errors.As(err, &wire) || wire.Code != jsonrpc.CodeInternalError || strings.Contains(wire.Message, "pq:") {
		t.Errorf("a failing actor read: %v", err)
	}
}

// TestTriageSaysWhenMoreAreBlocked: triage shows task_list's default page of 20 and says more wait.
func TestTriageSaysWhenMoreAreBlocked(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 21 {
		key := "ERG-" + strconv.Itoa(i+1)
		call(t, cs, "task_create", map[string]any{"title": "Stuck " + key, "idempotency_key": "c-" + key})
		call(t, cs, "task_block", map[string]any{"task": key, "reason": "Waiting", "blocked_on": "x", "idempotency_key": "b-" + key})
	}
	text, err := promptText(t, cs, "triage", nil)
	if err != nil || strings.Count(text, "\n- ERG-") != 20 || !strings.Contains(text, "More are blocked") {
		t.Errorf("triage of 21: %v %q", err, text)
	}
}
