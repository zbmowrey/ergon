package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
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
	cs, _, err := connect(t, agentToken)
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

// promptArgs fills each prompt so that its whole text shows; a new prompt needs a row here.
func promptArgs() map[string]map[string]string {
	return map[string]map[string]string{
		"file_task":   {"words": "W", "project": "ergon"},
		"work_task":   {"lane": "any"},
		"owner_queue": {},
		"triage":      {},
		"brief":       {"task": "ERG-1"},
	}
}

// TestPromptsNameOnlyWhatTheToolsTake: every tool a prompt names is in tools/list, and every
// argument it names beside a tool is in that tool's input schema, so an agent that follows the
// prompt is not refused with unknown_field (05#12).
func TestPromptsNameOnlyWhatTheToolsTake(t *testing.T) {
	cs := ownerSession(t)
	tools := toolArguments(t, cs)
	for i := range 21 { // one more than triage shows, so its last line does too
		task := map[string]any{"title": "Stuck", "idempotency_key": fmt.Sprintf("c-%d", i)}
		block := map[string]any{"task": fmt.Sprintf("ERG-%d", i+1), "reason": "Waits", "idempotency_key": fmt.Sprintf("b-%d", i)}
		if created, blocked := call(t, cs, "task_create", task), call(t, cs, "task_block", block); created.IsError || blocked.IsError {
			t.Fatal(created, blocked)
		}
	}
	list, err := cs.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list.Prompts {
		args, ok := promptArgs()[p.Name]
		if !ok {
			t.Errorf("%s: no arguments in promptArgs", p.Name)
			continue
		}
		text, err := promptText(t, cs, p.Name, args)
		if err != nil {
			t.Fatal(err)
		}
		for _, wrong := range misnamed(p.Description+"\n"+text, tools) {
			t.Errorf("%s: %s", p.Name, wrong)
		}
	}
}

// TestMisnamedFindsAWrongName: the check sees a wrong argument, one word or several, and a tool
// that is not there.
func TestMisnamedFindsAWrongName(t *testing.T) {
	tools := map[string][]string{"task_create": {"title", "parent_id"}, "task_update": {"lane"}, "task_list": {"status"}}
	for text, want := range map[string]int{
		"split it (task_create with parent_id) or reroute it (task_update of lane)": 0,
		"call task_create with a short title":                                       0,
		"split it (task_create with parent)":                                        1,
		"call task_create with a title and owner_word set":                          1,
		"call task_make":                      1,
		"task_list with status needs_owner":   0,
		"task_create with status needs_owner": 2,
	} {
		if got := misnamed(text, tools); len(got) != want {
			t.Errorf("%q: %v, want %d", text, got, want)
		}
	}
}

var (
	snakeName = regexp.MustCompile(`\b[a-z]+(?:_[a-z]+)+\b`)
	// namedArg is the word a prompt puts straight after a tool: "task_update of lane".
	namedArg = regexp.MustCompile(`\b([a-z]+(?:_[a-z]+)+) (?:with|of) ([a-z_]+)`)
)

// misnamed lists the names in text that are neither a tool nor an argument of the tool named
// last before them (or a status, for a tool that takes one), and the words straight after
// "<tool> with" or "<tool> of" that are not one of its arguments (articles aside).
func misnamed(text string, tools map[string][]string) []string {
	var wrong []string
	tool := ""
	for _, name := range snakeName.FindAllString(text, -1) {
		if _, ok := tools[name]; ok {
			tool = name
		} else if !slices.Contains(tools[tool], name) && (!slices.Contains(tools[tool], "status") || !slices.Contains([]string{"needs_owner", "in_review"}, name)) {
			wrong = append(wrong, fmt.Sprintf("%s is neither a tool nor an argument of %q", name, tool))
		}
	}
	for _, m := range namedArg.FindAllStringSubmatch(text, -1) {
		args, ok := tools[m[1]]
		plain := !strings.Contains(m[2], "_") // a snake_case name is judged above
		if ok && plain && !slices.Contains([]string{"a", "an", "the"}, m[2]) && !slices.Contains(args, m[2]) {
			wrong = append(wrong, fmt.Sprintf("%s is not an argument of %s", m[2], m[1]))
		}
	}
	return wrong
}

// toolArguments is each tool of tools/list with the names its input schema takes.
func toolArguments(t *testing.T, cs *sdk.ClientSession) map[string][]string {
	t.Helper()
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, tool := range list.Tools {
		b, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(b, &schema); err != nil {
			t.Fatal(err)
		}
		for name := range schema.Properties {
			out[tool.Name] = append(out[tool.Name], name)
		}
		if out[tool.Name] == nil {
			out[tool.Name] = []string{}
		}
	}
	return out
}
