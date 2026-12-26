package mcp_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/mcp"
)

type leakyActors struct{ ops.ActorStore }

func (leakyActors) Actor(context.Context, uuid.UUID) (domain.Actor, error) {
	return domain.Actor{}, errors.New(`pq: SELECT * FROM actors: relation "actors" does not exist at /srv/ergon/db.go:42; goroutine 7 [running]`)
}

// leakySession is agent-0's session on a core with leakyActors.
func leakySession(t *testing.T) *sdk.ClientSession {
	t.Helper()
	cs, _ := sessionPastTheGuard(t, func(p *ops.Ports) { p.Actors = leakyActors{p.Actors} })
	return cs
}

// S-07 criterion 3 on MCP: an unexpected failure is the tool error internal, retryable, whose
// details hold the request id and nothing else.
func TestS07_AC3_AnUnexpectedFailureIsInternalWithTheRequestIDOnlyOverMCP(t *testing.T) {
	cs := leakySession(t)
	res := call(t, cs, "actor_me", map[string]any{})
	var te mcp.ToolError
	remarshal(t, res.StructuredContent, &te)
	id, _ := te.Details["request_id"].(string)
	if !res.IsError || te.Code != "internal" || !te.Retryable || id == "" || len(te.Details) != 1 {
		t.Errorf("tool error %+v", te)
	}
	var text string
	if tc, ok := res.Content[0].(*sdk.TextContent); ok {
		text = tc.Text
	}
	for _, s := range []string{"SELECT", "relation", "/srv", "goroutine", "pq:"} {
		if strings.Contains(text, s) || strings.Contains(te.Message, s) {
			t.Errorf("the tool error holds %q: %s", s, text)
		}
	}
}
