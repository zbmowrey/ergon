package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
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
	}
}

func TestRecipe_MCPBudgetsOver1000Tasks(t *testing.T) {
	out := os.Getenv("ERGON_MCP_BUDGETS_OUT")
	if out == "" {
		out = filepath.Join(t.TempDir(), "mcp-budgets.md")
	}
	plant := plantedBudgets(t, os.Getenv("ERGON_MCP_BUDGETS_PLANT"))
	cs := ownerSession(t)
	big := strings.Repeat("x", 60*kb) // a markdown field near its limit
	heavy, version := seedRecipe(t, cs, big)
	budgets := recipeBudgets()
	var rows []budgetRow
	measure := func(tool, what string, args map[string]any, known ...bool) {
		t.Helper()
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %+v", tool, err, res.StructuredContent)
		}
		b, mErr := json.Marshal(res.StructuredContent)
		if mErr != nil {
			t.Fatal(mErr)
		}
		budget := budgets[tool]
		if what == "view summary" {
			budget = 1500 // 05#9.2: the summary is one task, 1,500 characters
		}
		p, planted := plant[tool]
		if planted {
			budget = p
		}
		rows = append(rows, budgetRow{tool: tool, call: what, budget: budget, got: len(b), known: len(known) > 0 && known[0] && !planted})
	}
	measure("task_list", "limit 100, every field", map[string]any{"limit": 100, "fields": []string{"description", "goal", "known_context", "tags"}}, true)
	measure("task_list", "default (20 rows)", map[string]any{})
	measure("task_get", "view full, include every part", map[string]any{"task": heavy, "view": "full", "include": []string{"links", "attachments"}}, true)
	measure("task_get", "view summary", map[string]any{"task": heavy, "view": "summary"})
	measure("task_history", "limit 200", map[string]any{"task": heavy, "limit": 200}, true)
	measure("comment_list", "limit 100", map[string]any{"task": heavy, "limit": 100}, true)
	measure("event_list", "limit 200 (phase 2 maximum; 05#9.2 says 500)", map[string]any{"limit": 200}, true)
	measure("tag_list", "limit 200", map[string]any{"limit": 200})
	measure("task_create", "every text field at its limit", map[string]any{"title": "write", "description": big, "goal": big, "known_context": big, "idempotency_key": "recipe-create"})
	measure("comment_add", "body at its limit", map[string]any{"task": heavy, "kind": "next", "body": big, "reason": "recipe", "idempotency_key": "recipe-comment"}, true)
	measure("task_update", "one field", map[string]any{"task": heavy, "status_note": "write", "expected_version": version, "idempotency_key": "recipe-update"})
	measure("actor_list", "all", map[string]any{})
	measure("actor_me", "", map[string]any{})
	measure("lane_list", "include archived", map[string]any{"include_archived": true})
	measure("meta_describe", "whole", map[string]any{})
	writeTable(t, out, rows)
	for _, r := range rows {
		if r.budget > 0 && r.got > r.budget && !r.known {
			t.Errorf("%s (%s): %d bytes, over its budget of %d (05#9.2)", r.tool, r.call, r.got, r.budget)
		}
	}
}

// seedRecipe makes the 1,000 tasks (every tenth holds maximum-size text), then gives the first one
// more comments than a page and more events than a page. It returns that task's key and version.
func seedRecipe(t *testing.T, cs *sdk.ClientSession, big string) (string, float64) {
	t.Helper()
	made := func(tool string, args map[string]any) map[string]any {
		t.Helper()
		res := call(t, cs, tool, args)
		if res.IsError {
			t.Fatalf("%s: %+v", tool, res.StructuredContent)
		}
		var m map[string]any
		remarshal(t, res.StructuredContent, &m)
		return m
	}
	var heavy string
	for i := range recipeTasks {
		args := map[string]any{
			"title": fmt.Sprintf("Made-up task %d: %s", i, strings.Repeat("title ", 20)), "type": []string{"task", "bug", "research", "chore"}[i%4],
			"priority": []string{"urgent", "high", "normal", "low"}[i%4], "tags": []string{"t" + strconv.Itoa(i%250), "set-" + strconv.Itoa(i%7)},
			"project": "p" + strconv.Itoa(i%5), "goal": strings.Repeat("goal ", 40), "description": strings.Repeat("some words ", 60),
		}
		if i%10 == 0 {
			args["description"], args["known_context"], args["goal"] = big, big, big
		}
		task, _ := made("task_create", args)["task"].(map[string]any)
		if i == 0 {
			heavy, _ = task["key"].(string)
		}
	}
	for i := range 130 {
		body := strings.Repeat("comment ", 100)
		if i%13 == 0 {
			body = big
		}
		made("comment_add", map[string]any{"task": heavy, "kind": "next", "body": body, "reason": "recipe"})
	}
	version := 1.0
	for i := range 220 {
		upd := made("task_update", map[string]any{"task": heavy, "status_note": "note " + strconv.Itoa(i), "expected_version": version})
		task, _ := upd["task"].(map[string]any)
		version, _ = task["version"].(float64)
	}
	return heavy, version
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
	fmt.Fprintf(&b, "# MCP answer sizes over %d made-up tasks (E3.2, W3-02)\n\n", recipeTasks)
	b.WriteString("Written by `just mcp-budgets` (internal/mcp/budget_test.go). Bytes are the serialized structured answer; ")
	b.WriteString("budgets are 05#9.2. A tool with no stated budget shows `-`.\n\n| Tool | Call | Answer bytes | Budget | Status |\n|---|---|---|---|---|\n")
	for _, r := range rows {
		budget, status := "-", "no budget stated"
		if r.budget > 0 {
			budget, status = strconv.Itoa(r.budget), "within"
			if r.got > r.budget {
				status = "OVER"
				if r.known {
					status = "OVER, known at baseline: W3-10 builds the cap, or a decision moves the budget (comment_add echoes the body)"
				}
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %s |\n", r.tool, r.call, r.got, budget, status)
	}
	if err := os.WriteFile(filepath.Clean(path), []byte(b.String()), 0o600); err != nil { //nolint:gosec // the recipe's own output path, named by the operator
		t.Fatal(err)
	}
}
