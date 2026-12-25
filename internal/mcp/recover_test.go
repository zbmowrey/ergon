package mcp_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
)

// panickyActors panics with the value fail makes, once for each time it is set.
type panickyActors struct {
	ops.ActorStore
	fail *func() any
}

func (a panickyActors) Actor(ctx context.Context, id uuid.UUID) (domain.Actor, error) {
	if fail := *a.fail; fail != nil {
		*a.fail = nil
		panic(fail())
	}
	return a.ActorStore.Actor(ctx, id)
}

// panicWords stand for a call's arguments, which a panic's value may quote.
const panicWords = "made-up words of a caller"

func quotingPanic() any { return "cannot store " + panicWords }

func runtimePanic() any {
	var none []int
	return none[len(panicWords)]
}

// TestAPanicInOneCallLeavesTheServerUp: ERG-2225. A panic in a tool, a resource or a prompt is
// answered as an internal error, logged once with its stack and none of the arguments, and counted
// as an error; the next call on the same server works.
func TestAPanicInOneCallLeavesTheServerUp(t *testing.T) {
	var fail func() any
	h := harness.NewCore(t, func(p *ops.Ports) { p.Actors = panickyActors{p.Actors, &fail} })
	var outcomes []string
	observed := cfg
	observed.OnTool = func(tool, outcome string) { outcomes = append(outcomes, tool+" "+outcome) }
	srv := httptest.NewServer(mcp.New(h.Core, observed))
	t.Cleanup(srv.Close)
	cs := session(t, srv.URL, "t")
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	tool := func(t *testing.T) {
		t.Helper()
		var te mcp.ToolError
		res := call(t, cs, "task_create", map[string]any{"title": panicWords, "idempotency_key": "panic"})
		remarshal(t, res.StructuredContent, &te)
		if id, _ := te.Details["request_id"].(string); !res.IsError || te.Code != "internal" || !te.Retryable || id == "" || len(te.Details) != 1 {
			t.Errorf("isError %v, %+v; want internal with the request id only", res.IsError, te)
		}
	}
	rpc := func(t *testing.T, err error) {
		t.Helper()
		var wire *jsonrpc.Error
		if !errors.As(err, &wire) || wire.Code != jsonrpc.CodeInternalError || strings.Contains(wire.Message+string(wire.Data), "panicked") {
			t.Errorf("%v; want an internal error that names no cause", err)
		}
	}
	for _, c := range []struct {
		name, logged string
		fail         func() any
		do           func(*testing.T)
	}{
		{"tool", "tools/call task_create panicked: a string, not shown", quotingPanic, tool},
		{"tool, runtime error", "tools/call task_create panicked: runtime error: index out of range", runtimePanic, tool},
		{"resource", "resources/read panicked: a string, not shown", quotingPanic, func(t *testing.T) {
			_, err := readJSON(t, cs, "ergon://meta")
			rpc(t, err)
		}},
		{"prompt", "prompts/get panicked: a string, not shown", quotingPanic, func(t *testing.T) {
			_, err := promptText(t, cs, "file_task", map[string]string{"words": panicWords})
			rpc(t, err)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			log.Reset()
			fail = c.fail
			c.do(t)
			if fail != nil {
				t.Fatal("the call did not reach the panic")
			}
			line := log.String()
			if strings.Count(line, "\n") != 1 || !strings.Contains(line, c.logged) || !strings.Contains(line, "panickyActors.Actor") {
				t.Errorf("logged %q; want one line with %q and the stack", line, c.logged)
			}
			if strings.Contains(line, panicWords) {
				t.Errorf("the log quotes the arguments: %s", line)
			}
			if res := call(t, cs, "actor_me", map[string]any{}); res.IsError {
				t.Errorf("the next call failed: %+v", res.StructuredContent)
			}
		})
	}
	want := []string{"task_create error", "actor_me ok", "task_create error", "actor_me ok", "actor_me ok", "actor_me ok"}
	if !slices.Equal(outcomes, want) {
		t.Errorf("counted %v, want %v", outcomes, want)
	}
	if res := call(t, cs, "task_create", map[string]any{"title": "Again", "idempotency_key": "panic"}); res.IsError {
		t.Errorf("the key of a call that panicked is not free: %+v", res.StructuredContent)
	}
}
