package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// goldenPath is the MCP contract: the tools/list answer for the full capability set (05#16, D6).
const goldenPath = "testdata/tools_list.golden.jsonl"

// TestToolsListIsTheGolden: the tools/list answer equals the golden file, so a change to a tool's
// name, schema, annotations or description shows in review (05#16). The file is written only by
// hand (`just contract`, which sets ERGON_WRITE_GOLDEN), never in CI (T5).
func TestToolsListIsTheGolden(t *testing.T) {
	got := toolsList(t)
	if os.Getenv("ERGON_WRITE_GOLDEN") == "1" {
		if err := os.WriteFile(goldenPath, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("tools/list differs from %s: run just contract and review the diff", goldenPath)
	}
}

// TestToolsListIsWithinItsBudget: the serialized tools/list for the full set is within 168 KB
// (05#9.1), so the schemas an agent carries stay a number a test checks. The budget is friction, not
// a stop (decision W2-24d): near it, trim first; if trims cannot keep it under, raise it with headroom.
func TestToolsListIsWithinItsBudget(t *testing.T) {
	if n := len(toolsList(t)); n > 168<<10 {
		t.Errorf("tools/list is %d bytes, over the 168 KB budget of 05#9.1", n)
	}
}

// TestToolsListForAReadTokenIsWithinItsBudget: a read-only token's tools/list is within 96 KB
// (05#9.1; decision W2-37b raised it from 28 KB, which comment_list had already crossed; W4-04c
// from 64 KB, which attempt_finish crossed; W4-11c from 80 KB, which attempt_record_usage crossed).
func TestToolsListForAReadTokenIsWithinItsBudget(t *testing.T) {
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	srv := httptest.NewServer(mcp.New(h.Core, c))
	t.Cleanup(srv.Close)
	read := []domain.Capability{domain.CapRead}
	list, err := session(t, srv.URL, harness.Token(t, h, "reader", read, read)).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tool := range list.Tools {
		b, err := json.Marshal(tool)
		if err != nil {
			t.Fatal(err)
		}
		n += len(b) + 1
	}
	if n > 96<<10 {
		t.Errorf("a read token's tools/list is %d bytes, over the 96 KB budget of 05#9.1", n)
	}
}

// promptsGoldenPath is the rest of the MCP contract: prompts/list, resources/list and
// resources/templates/list for the full capability set (05#16), one entry a line.
const promptsGoldenPath = "testdata/prompts_resources.golden.jsonl"

// TestPromptsAndResourcesAreTheGolden: the prompts and resources the owner lists equal the golden
// file, written only by hand (`just contract`).
func TestPromptsAndResourcesAreTheGolden(t *testing.T) {
	cs := ownerSession(t)
	ctx := context.Background()
	prompts, err := cs.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	resources, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	templates, err := cs.ListResourceTemplates(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, v := range []any{prompts.Prompts, resources.Resources, templates.ResourceTemplates} {
		b, merr := json.Marshal(v)
		if merr != nil {
			t.Fatal(merr)
		}
		out.Write(append(b, '\n'))
	}
	if os.Getenv("ERGON_WRITE_GOLDEN") == "1" {
		if werr := os.WriteFile(promptsGoldenPath, out.Bytes(), 0o600); werr != nil {
			t.Fatal(werr)
		}
	}
	want, err := os.ReadFile(promptsGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Errorf("prompts and resources differ from %s: run just contract and review the diff", promptsGoldenPath)
	}
}

func toolsList(t *testing.T) []byte {
	t.Helper()
	list, err := ownerSession(t).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// One tool a line: a change shows as the line of the tool it changes.
	var out bytes.Buffer
	for _, tool := range list.Tools {
		b, err := json.Marshal(tool)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(b, '\n'))
	}
	return out.Bytes()
}
