package mcp_test

import (
	"context"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func promptText(t *testing.T, cs *sdk.ClientSession, name string, args map[string]string) (string, error) {
	t.Helper()
	res, err := cs.GetPrompt(context.Background(), &sdk.GetPromptParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	if len(res.Messages) != 1 || res.Messages[0].Role != "user" {
		t.Fatalf("%s: %+v", name, res.Messages)
	}
	text, _ := res.Messages[0].Content.(*sdk.TextContent)
	if text == nil {
		t.Fatalf("%s: not text", name)
	}
	return text.Text, nil
}

// TestPromptsFillThemselvesWithReads: file_task keeps the owner's words verbatim and names the
// filing tools; brief is task_bundle's brief; triage lists the blocked tasks with what each waits
// for; a required argument left out, or a task that is not there, is refused (05#12).
func TestPromptsFillThemselvesWithReads(t *testing.T) {
	cs, _, err := connect(t, "t")
	if err != nil {
		t.Fatal(err)
	}
	checkFileTask(t, cs)
	for _, args := range []map[string]any{
		{"title": "Briefed", "scope": "Only this", "idempotency_key": "k-1"},
		{"title": "Stuck", "idempotency_key": "k-2"},
	} {
		if res := call(t, cs, "task_create", args); res.IsError {
			t.Fatal(res)
		}
	}
	if res := call(t, cs, "task_block", map[string]any{"task": "ERG-2", "reason": "No access", "blocked_on": "the owner's key", "idempotency_key": "k-3"}); res.IsError {
		t.Fatal(res)
	}
	text, err := promptText(t, cs, "brief", map[string]string{"task": "ERG-1"})
	brief, _ := call(t, cs, "task_bundle", map[string]any{"task": "ERG-1", "format": "brief"}).Content[0].(*sdk.TextContent)
	if err != nil || brief == nil || text != brief.Text {
		t.Errorf("brief: %v %q", err, text)
	}
	checkTriage(t, cs)
	for name, args := range map[string]map[string]string{"file_task": {}, "brief": {"task": "ERG-9"}} {
		if _, err := promptText(t, cs, name, args); err == nil {
			t.Errorf("%s %v: no error", name, args)
		}
	}
}

// checkFileTask: file_task names the filing tools and ends with the owner's words verbatim.
func checkFileTask(t *testing.T, cs *sdk.ClientSession) {
	t.Helper()
	words := "Please make the export \"fast\", ünïcode kept"
	text, err := promptText(t, cs, "file_task", map[string]string{"words": words, "project": "ergon"})
	if err != nil || !strings.HasSuffix(text, "\n\n"+words) || !strings.Contains(text, "task_search") ||
		!strings.Contains(text, "task_create") || !strings.Contains(text, `project "ergon"`) {
		t.Errorf("file_task: %v %q", err, text)
	}
}

// checkTriage: triage lists ERG-2, blocked, with what it waits for, and not ERG-1; a lane with no
// blocked task says so.
func checkTriage(t *testing.T, cs *sdk.ClientSession) {
	t.Helper()
	text, err := promptText(t, cs, "triage", nil)
	if err != nil || !strings.Contains(text, "- ERG-2 · Stuck ·") || !strings.Contains(text, "waits for: the owner's key") || strings.Contains(text, "ERG-1") {
		t.Errorf("triage: %v %q", err, text)
	}
	if text, err = promptText(t, cs, "triage", map[string]string{"lane": "nowhere"}); err != nil || !strings.Contains(text, "No task is blocked.") {
		t.Errorf("triage of an empty lane: %v %q", err, text)
	}
}
