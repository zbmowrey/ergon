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
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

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

func runtimePanic() any { return strings.Fields("")[len(panicWords)] }

// TestAPanicInOneCallLeavesTheServerUp: ERG-2225. A panic in a tool, a resource or a prompt is
// answered as an internal error, logged once with its stack and none of the arguments, and counted
// as an error; the next call on the same server works.
func TestAPanicInOneCallLeavesTheServerUp(t *testing.T) {
	var fail func() any
	h := harness.NewCore(t, func(p *ops.Ports) { p.Actors = panickyActors{p.Actors, &fail} })
	var outcomes []string
	harness.SignIn(t, h, harness.CountingID(900))
	observed := agentConfig(t, harness.NewCore(t)) // the guard reads no actor that panics
	observed.OnTool = func(tool, outcome string) { outcomes = append(outcomes, tool+" "+outcome) }
	srv := httptest.NewServer(mcp.New(h.Core, observed))
	t.Cleanup(srv.Close)
	cs := session(t, srv.URL, agentToken)
	log := captureLog(t)

	for _, c := range []struct {
		name, logged string
		fail         func() any
		do           func(*testing.T, *sdk.ClientSession)
	}{
		{"tool", "tools/call task_create panicked: a string, not shown", quotingPanic, toolPanics},
		{"tool, runtime error", "tools/call task_create panicked: runtime error: index out of range", runtimePanic, toolPanics},
		{"resource", "resources/read panicked: a string, not shown", quotingPanic, resourcePanics},
		{"prompt", "prompts/get panicked: a string, not shown", quotingPanic, promptPanics},
		{"list", "tools/list panicked: a string, not shown", quotingPanic, listPanics},
	} {
		t.Run(c.name, func(t *testing.T) {
			log.Reset()
			fail = c.fail
			c.do(t, cs)
			if fail != nil {
				t.Fatal("the call did not reach the panic")
			}
			checkPanicLine(t, log.String(), c.logged)
			if res := call(t, cs, "actor_me", map[string]any{}); res.IsError {
				t.Errorf("the next call failed: %+v", res.StructuredContent)
			}
		})
	}
	want := []string{"task_create error", "actor_me ok", "task_create error", "actor_me ok", "actor_me ok", "actor_me ok", "actor_me ok"}
	if !slices.Equal(outcomes, want) {
		t.Errorf("counted %v, want %v", outcomes, want)
	}
}

// panickyUnit panics inside the unit once its work is done, once for each time armed is set.
type panickyUnit struct {
	ops.UnitOfWork
	armed *bool
}

func (u panickyUnit) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	return u.UnitOfWork.Do(ctx, func(ctx context.Context) error {
		err := fn(ctx)
		if *u.armed {
			*u.armed = false
			panic(quotingPanic())
		}
		return err
	})
}

// TestAWriteThatPanicsLeavesNothing: ERG-2225. A write that panics before its commit is undone, so
// the same key then does the work once.
func TestAWriteThatPanicsLeavesNothing(t *testing.T) {
	var armed bool
	cs, h, err := connect(t, agentToken, func(p *ops.Ports) { p.Unit = panickyUnit{p.Unit, &armed} })
	if err != nil {
		t.Fatal(err)
	}
	before, err := h.Store.HighWaterSeq(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	armed = true
	toolPanics(t, cs)
	if after, err := h.Store.HighWaterSeq(context.Background()); armed || err != nil || after != before {
		t.Errorf("still armed %v; the call left %d events, %v; want none", armed, after-before, err)
	}
	if res := call(t, cs, "task_create", map[string]any{"title": "Again", "idempotency_key": "panic"}); res.IsError {
		t.Errorf("the key of a call that panicked is not free: %+v", res.StructuredContent)
	}
}

// captureLog sends the default logger's lines to a buffer for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &log
}

// checkPanicLine wants one log line, with logged and the stack and without the arguments.
func checkPanicLine(t *testing.T, line, logged string) {
	t.Helper()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, logged) || !strings.Contains(line, "panickyActors.Actor") {
		t.Errorf("logged %q; want one line with %q and the stack", line, logged)
	}
	if strings.Contains(line, panicWords) {
		t.Errorf("the log quotes the arguments: %s", line)
	}
}

func toolPanics(t *testing.T, cs *sdk.ClientSession) {
	t.Helper()
	var te mcp.ToolError
	res := call(t, cs, "task_create", map[string]any{"title": panicWords, "idempotency_key": "panic"})
	remarshal(t, res.StructuredContent, &te)
	if id, _ := te.Details["request_id"].(string); !res.IsError || te.Code != "internal" || !te.Retryable || id == "" || len(te.Details) != 1 {
		t.Errorf("isError %v, %+v; want internal with the request id only", res.IsError, te)
	}
}

func resourcePanics(t *testing.T, cs *sdk.ClientSession) {
	t.Helper()
	_, err := readJSON(t, cs, "ergon://meta")
	checkInternalRPC(t, err)
}

func promptPanics(t *testing.T, cs *sdk.ClientSession) {
	t.Helper()
	_, err := promptText(t, cs, "file_task", map[string]string{"words": panicWords})
	checkInternalRPC(t, err)
}

func listPanics(t *testing.T, cs *sdk.ClientSession) {
	t.Helper()
	_, err := cs.ListTools(context.Background(), nil)
	checkInternalRPC(t, err)
}

func checkInternalRPC(t *testing.T, err error) {
	t.Helper()
	var wire *jsonrpc.Error
	if !errors.As(err, &wire) || wire.Code != jsonrpc.CodeInternalError || strings.Contains(wire.Message+string(wire.Data), "panicked") {
		t.Errorf("%v; want an internal error that names no cause", err)
	}
}
