package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
	"github.com/zbmowrey/ergon/internal/transport"
)

// The MCP budget recipe (E3.2, roadmap W3-02): seed 1,000 made-up tasks in a scratch instance, call
// each MCP tool where its answer is largest (the maximum limit, fixtures of maximum-size fields) and
// hold the answer to its 05#9 budget. ERGON_MCP_BUDGETS_OUT names the table to write (just
// mcp-budgets writes evidence/e3/mcp-budgets.md); without it the table goes to a temporary folder. A
// tool over its budget that was not over at the phase 2 baseline fails the test, so the recipe exits 1.
// ERGON_MCP_BUDGETS_PLANT="tool=bytes,..." replaces a budget (the canary: just mcp-budgets-canary).

const (
	recipeTasks = 1000
	kb          = 1 << 10
)

// budgetRow is one measured call: the answer's structured bytes, and the budget of 05#9.
type budgetRow struct {
	tool, call string
	budget     int  // 0: 05#9 states none
	got        int  // the answer's bytes
	known      bool // over its budget at the phase 2 baseline (W3-10 builds the caps): recorded, not failed
}

// recipeBudgets are the byte budgets of 05#9.2 by tool name; a write is 8 KB.
func recipeBudgets() map[string]int {
	return map[string]int{
		"task_list": 32 * kb, "task_get": 64 * kb, "task_history": 64 * kb, "comment_list": 32 * kb,
		"event_list": 128 * kb, "tag_list": 16 * kb, "task_create": 8 * kb, "comment_add": 8 * kb, "task_update": 8 * kb,
		"task_search": 8 * kb, "task_bundle": 64 * kb, "attachment_list": 32 * kb, "attachment_upload": 8 * kb,
		"attachment_download": 256 * kb, "flow_summary": 16 * kb,
	}
}

// callBudgets are budgets of 05#9.2 that depend on the call, not only the tool.
func callBudgets() map[string]int {
	return map[string]int{
		"task_get/view summary":                           1500,     // the summary is one task, 1,500 characters
		"task_search/default (no limit)":                  4000,     // 4,000 characters unless limit is named
		"task_bundle/heavy task, max_bytes 200 KB":        200 * kb, // C-06's limit for one read
		"task_bundle/heavy task, max_bytes 200 KB, brief": 200 * kb,
		"attachment_download/text, 256 KB a call":         257 * kb, // 256 KB of text plus the attachment's fields
	}
}

func TestRecipe_MCPBudgetsOver1000Tasks(t *testing.T) {
	out := os.Getenv("ERGON_MCP_BUDGETS_OUT")
	if out == "" {
		out = filepath.Join(t.TempDir(), "mcp-budgets.md")
	}
	plant := plantedBudgets(t, os.Getenv("ERGON_MCP_BUDGETS_PLANT"))
	cs, seed := unhurriedSession(t)
	big := strings.Repeat("x", 60*kb) // a markdown field near its limit
	heavy, version := seed.tasks(t, big)
	file := seed.attachments(t, heavy)
	budgets := recipeBudgets()
	var rows []budgetRow
	measure := func(tool, what string, args map[string]any, known ...bool) {
		t.Helper()
		got := answerBytes(t, cs, tool, args)
		budget := budgets[tool]
		if b, ok := callBudgets()[tool+"/"+what]; ok {
			budget = b
		}
		p, planted := plant[tool]
		if planted {
			budget = p
		}
		rows = append(rows, budgetRow{tool: tool, call: what, budget: budget, got: got, known: len(known) > 0 && known[0] && !planted})
	}
	measure("task_list", "limit 100, every field", map[string]any{"limit": 100, "fields": []string{"description", "goal", "known_context", "tags"}}, true)
	measure("task_list", "default (20 rows)", map[string]any{})
	measure("task_get", "view full, include every part", map[string]any{"task": heavy, "view": "full", "include": []string{"links", "attachments", "comments"}}, true)
	measure("task_get", "view summary", map[string]any{"task": heavy, "view": "summary"})
	measure("task_history", "limit 200", map[string]any{"task": heavy, "limit": 200}, true)
	measure("comment_list", "limit 100", map[string]any{"task": heavy, "limit": 100}, true)
	measure("event_list", "limit 200 (phase 2 maximum; 05#9.2 says 500)", map[string]any{"limit": 200}, true)
	measure("tag_list", "limit 200", map[string]any{"limit": 200})
	measure("flow_summary", "limit 50, 366 days", map[string]any{"limit": 50, "days": 366})
	measure("task_create", "every text field at its limit", map[string]any{"title": "write", "description": big, "goal": big, "known_context": big, "idempotency_key": "recipe-create"})
	measure("comment_add", "body at its limit", map[string]any{"task": heavy, "kind": "next", "body": big, "reason": "recipe", "idempotency_key": "recipe-comment"}, true)
	measure("task_update", "one field", map[string]any{"task": heavy, "status_note": "write", "expected_version": version, "idempotency_key": "recipe-update"})
	measure("actor_list", "all", map[string]any{})
	measure("actor_me", "", map[string]any{})
	measure("lane_list", "include archived", map[string]any{"include_archived": true})
	measure("meta_describe", "whole", map[string]any{})
	// Phase 3's tools (W3-13, the rerun of E3.2 on the exit release).
	measure("task_search", "default (no limit)", map[string]any{"q": "made-up task"})
	measure("task_search", "limit 25", map[string]any{"q": "made-up task", "limit": 25})
	// The heavy task's never-cut sections (its contract fields at 60 KB, the latest 20 comments) are
	// over any budget by themselves (05#9.3); a task of ordinary size shows the typical answer.
	measure("task_bundle", "heavy task, default (64 KB)", map[string]any{"task": heavy}, true)
	measure("task_bundle", "heavy task, max_bytes 200 KB", map[string]any{"task": heavy, "max_bytes": 200 * kb}, true)
	measure("task_bundle", "heavy task, max_bytes 200 KB, brief", map[string]any{"task": heavy, "max_bytes": 200 * kb, "format": "brief"}, true)
	measure("task_bundle", "ordinary task, default (64 KB)", map[string]any{"task": "ERG-2"})
	measure("task_bundle", "ordinary task, brief", map[string]any{"task": "ERG-2", "format": "brief"})
	measure("attachment_list", "limit 100", map[string]any{"task": heavy, "limit": 100})
	measure("attachment_get", "one", map[string]any{"attachment": file})
	measure("attachment_download", "text, 256 KB a call", map[string]any{"attachment": file})
	measure("attachment_upload", "text at its limit", map[string]any{"task": heavy, "file_name": "w.txt", "text": strings.Repeat("y", 250*kb), "idempotency_key": "recipe-upload"})
	measure("task_create_batch", "50 items, a description at its limit", map[string]any{"items": batchItems(big), "idempotency_key": "recipe-batch"})
	writeTable(t, out, rows)
	for _, r := range rows {
		if r.budget > 0 && r.got > r.budget && !r.known {
			t.Errorf("%s (%s): %d bytes, over its budget of %d (05#9.2)", r.tool, r.call, r.got, r.budget)
		}
	}
}

// unhurriedSession is ownerSession on a server whose calls have an hour. The recipe counts bytes: with
// the tool's own 10 seconds, its largest call failed on a slow machine (ERG-1824). What a call past
// its deadline is answered has its own test, TestACallPastItsDeadlineIsAnswered. The seeder writes to the
// same core as the session's actor, over MCP as far as the rows can tell.
func unhurriedSession(t *testing.T) (*sdk.ClientSession, seeder) {
	t.Helper()
	h := harness.NewCore(t)
	c := transport.Config{Verify: h.Authenticate}
	limit := transport.LimitMCP
	limit.Timeout = time.Hour
	srv := httptest.NewServer(mcp.NewLimited(h.Core, c, limit))
	t.Cleanup(srv.Close)
	token := harness.Token(t, h, domain.OwnerHandle, nil, domain.AllCapabilities())
	who, err := h.Authenticate(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	as := domain.Caller{ActorID: who.Actor, Scopes: who.Scopes, Credential: who.Credential, Surface: domain.SurfaceMCP}
	return session(t, srv.URL, token), seeder{core: h.Core, as: as}
}

// seeder makes the recipe's rows through the core. Sent as MCP calls they were most of the recipe's
// time under the race detector (ERG-1848), and no answer to them is measured.
type seeder struct {
	core *ops.Core
	as   domain.Caller
}

// answerBytes calls one tool and returns the size of its structured answer; a refusal fails the test.
func answerBytes(t *testing.T, cs *sdk.ClientSession, tool string, args map[string]any) int {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if res.IsError {
		t.Fatalf("%s: %+v", tool, res.StructuredContent)
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	return len(b)
}

// caller is the seeder's identity for one write, with a request id and an idempotency key of its own as
// each MCP call has: both are in the events that the recipe measures.
func (s seeder) caller() domain.Caller {
	c := s.as
	c.RequestID, c.IdempotencyKey = uuid.NewString(), uuid.NewString()
	return c
}

// tasks makes the 1,000 tasks (every tenth holds maximum-size text), then gives the first one more
// comments than a page and more events than a page. It returns that task's key and version.
func (s seeder) tasks(t *testing.T, big string) (string, int64) {
	t.Helper()
	ctx := context.Background()
	var heavy string
	for i := range recipeTasks {
		fields := domain.Input{
			"title": fmt.Sprintf("Made-up task %d: %s", i, strings.Repeat("title ", 20)), "type": []string{"task", "bug", "research", "chore"}[i%4],
			"priority": []string{"urgent", "high", "normal", "low"}[i%4], "tags": []string{"t" + strconv.Itoa(i%250), "set-" + strconv.Itoa(i%7)},
			"project": "p" + strconv.Itoa(i%5), "goal": strings.Repeat("goal ", 40), "description": strings.Repeat("some words ", 60),
		}
		if i%10 == 0 {
			fields["description"], fields["known_context"], fields["goal"] = big, big, big
		}
		task, err := s.core.CreateTask(ctx, s.caller(), ops.TaskInput{Fields: fields})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			heavy = task.Key
		}
	}
	for i := range 130 {
		body := strings.Repeat("comment ", 100)
		if i%13 == 0 {
			body = big
		}
		if _, err := s.core.AddComment(ctx, s.caller(), ops.CommentAdd{Task: heavy, Comment: domain.CommentInput{Kind: new("next"), Body: &body}, Reason: new("recipe")}); err != nil {
			t.Fatal(err)
		}
	}
	version := int64(1)
	for i := range 220 {
		got, err := s.core.UpdateTask(ctx, s.caller(), ops.TaskUpdate{Task: heavy, Fields: domain.Input{"status_note": "note " + strconv.Itoa(i)}, ExpectedVersion: &version})
		if err != nil {
			t.Fatal(err)
		}
		version = got.Task.Version
	}
	return heavy, version
}

// attachments gives the heavy task 150 text attachments with long descriptions and one text file at
// the MCP limit (256 KB); it returns that file's id.
func (s seeder) attachments(t *testing.T, heavy string) string {
	t.Helper()
	upload := func(name, text string, description *string) domain.Attachment {
		t.Helper()
		got, err := s.core.UploadAttachment(context.Background(), s.caller(), ops.AttachmentUpload{
			Task: heavy, Body: strings.NewReader(text),
			File: domain.FileInput{FileName: name, Description: description, Size: int64(len(text))},
		})
		if err != nil {
			t.Fatal(err)
		}
		return got.Attachment
	}
	for i := range 150 {
		upload(fmt.Sprintf("note-%d.txt", i), "small", new(strings.Repeat("about this file ", 30)))
	}
	return upload("big.txt", strings.Repeat("z", 256*kb), nil).ID.String()
}

// batchItems is task_create_batch's largest call: 50 items, each with a description near its limit
// (two such fields would pass MCP's 4 MiB request limit, 05#3).
func batchItems(big string) []map[string]any {
	items := make([]map[string]any, 50)
	for i := range items {
		items[i] = map[string]any{"title": fmt.Sprintf("Batch %d", i), "local_name": fmt.Sprintf("b%d", i), "description": big}
	}
	return items
}

// plantedBudgets reads "tool=bytes,tool=bytes".
func plantedBudgets(t *testing.T, s string) map[string]int {
	t.Helper()
	m := map[string]int{}
	for kv := range strings.SplitSeq(s, ",") {
		if kv == "" {
			continue
		}
		k, v, _ := strings.Cut(kv, "=")
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("ERGON_MCP_BUDGETS_PLANT %q: %v", kv, err)
		}
		m[k] = n
	}
	return m
}

func writeTable(t *testing.T, path string, rows []budgetRow) {
	t.Helper()
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].tool < rows[j].tool })
	var b strings.Builder
	fmt.Fprintf(&b, "# MCP answer sizes over %d made-up tasks (E3.2: W3-02, rerun W3-13)\n\n", recipeTasks)
	b.WriteString("Written by `just mcp-budgets` (internal/mcp/budget_test.go). Bytes are the serialized structured answer; ")
	b.WriteString("budgets are 05#9.2. A tool with no stated budget shows `-`. ")
	b.WriteString("A known row is over by worst-case text (every field near its 64 KB limit): the byte caps of 05#9.2 (a page ending early, a long field cut) are not built; decision W3-13a keeps the budgets and owes the caps to a later row.\n\n| Tool | Call | Answer bytes | Budget | Status |\n|---|---|---|---|---|\n")
	for _, r := range rows {
		budget, status := "-", "no budget stated"
		if r.budget > 0 {
			budget, status = strconv.Itoa(r.budget), "within"
			if r.got > r.budget {
				status = "OVER"
				if r.known {
					status = "OVER, known at baseline: byte cap owed (decision W3-13a)"
				}
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %s |\n", r.tool, r.call, r.got, budget, status)
	}
	if err := os.WriteFile(filepath.Clean(path), []byte(b.String()), 0o600); err != nil { //nolint:gosec // the recipe's own output path, named by the operator
		t.Fatal(err)
	}
}
