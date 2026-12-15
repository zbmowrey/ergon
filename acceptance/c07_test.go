package acceptance_test

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// C-07: get a brief in Conductor's format, with nothing lost (docs/requirements/consumer.md):
// task.bundle with format brief over REST (text/markdown) and MCP (the text block), as the C-06
// agent. P-09 criteria 2 and 3 read the same brief as the Producer.

// briefLabels are the ten contract sections of 08#6 (B-1), with the field each shows.
var briefLabels = [][2]string{
	{"owner_words", "Owner's words"},
	{"goal", "Goal"},
	{"scope", "Scope"},
	{"allowed_changes", "Allowed changes"},
	{"verification", "Verification"},
	{"prohibited", "Prohibited"},
	{"data_handling", "Data handling"},
	{"known_context", "Known context"},
	{"deliverable", "Output"},
	{"escalation", "Escalation"},
}

// briefOver reads a task's brief over one surface as the holder of secret.
func briefOver(t *testing.T, secret, surface, task string) string {
	t.Helper()
	if surface == "mcp" {
		out, code := tool(t, mcpSessionAs(t, secret), "task_bundle", map[string]any{"task": task, "format": "brief"})
		if code != "" || out["key"] != task {
			t.Fatalf("task_bundle brief: %s %v", code, out)
		}
		return str(out["brief"])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/tasks/"+task+"/bundle?format=brief", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/markdown; charset=utf-8" {
		t.Fatalf("GET bundle?format=brief: %d %s %v\n%s", res.StatusCode, res.Header.Get("Content-Type"), err, b)
	}
	return string(b)
}

// sections reads the ten contract sections back from a brief, as a dispatcher would: each label's
// text up to the blank line before the next heading of 08#6, a backslash before an escaped label
// line taken off (B-4). A section missing from the brief is absent from the map.
func sections(brief string) map[string]string {
	out := map[string]string{}
	lines := strings.Split(brief, "\n")
	for i, l := range lines {
		for _, lb := range briefLabels {
			if l == "## "+lb[1] {
				out[lb[0]] = strings.Join(unescaped(lines[i+1:nextHeading(lines, i+1)-1]), "\n")
			}
		}
	}
	return out
}

// headings are the level-2 headings of 08#6 after the ten (and 04#8.1's last).
var headings = []string{
	"Description", "Part of", "Depends on", "Other links", "Earlier attempts", "Questions and answers", "Comments",
	"Attachments", "Changed since you last read", "Left out",
}

func isHeading(l string) bool {
	name, ok := strings.CutPrefix(l, "## ")
	return ok && (slices.Contains(headings, name) || slices.ContainsFunc(briefLabels, func(lb [2]string) bool { return lb[1] == name }))
}

// nextHeading is the index of the first heading at or after from, or the end.
func nextHeading(lines []string, from int) int {
	for j := from; j < len(lines); j++ {
		if isHeading(lines[j]) {
			return j
		}
	}
	return len(lines)
}

// unescaped is the lines with one backslash taken off each escaped heading (B-4).
func unescaped(lines []string) []string {
	out := slices.Clone(lines)
	for k, l := range out {
		if strings.HasPrefix(l, "\\") && isHeading(strings.TrimLeft(l, "\\")) {
			out[k] = l[1:]
		}
	}
	return out
}

// fullContract files a task with every contract field set, as the holder of secret, each field
// holding a line that is one of the labels (B-4).
func fullContract(t *testing.T, secret, title string) (string, map[string]string) {
	t.Helper()
	body := map[string]any{"title": unique(title)}
	want := map[string]string{}
	for _, lb := range briefLabels {
		want[lb[0]] = written(lb[0]) + "## Goal\nthe end of " + lb[1]
		body[lb[0]] = want[lb[0]]
	}
	return fileFor(t, secret, body), want
}

func TestC07_AC1_EveryContractFieldAppearsUnderItsUsualLabelWordForWord(t *testing.T) {
	key, want := fullContract(t, bundler(t), "C07 AC1")
	for _, s := range []string{"rest", "mcp"} {
		brief := briefOver(t, bundler(t), s, key) + "\n" // the last section ends the document
		for _, lb := range briefLabels {
			if !strings.Contains(brief, "\n## "+lb[1]+"\n"+strings.Replace(want[lb[0]], "\n## Goal\n", "\n\\## Goal\n", 1)+"\n\n") {
				t.Errorf("%s: %s is not under %q word for word:\n%s", s, lb[0], lb[1], brief)
			}
		}
	}
}

func TestC07_AC2_AnEmptyContractFieldShowsNoneAndTheRenderDoesNotFail(t *testing.T) {
	key := fileFor(t, bundler(t), map[string]any{"title": unique("C07 AC2"), "goal": "Only the goal"})
	for _, s := range []string{"rest", "mcp"} {
		got := sections(briefOver(t, bundler(t), s, key))
		for _, lb := range briefLabels {
			if want := map[bool]string{true: "Only the goal", false: "none"}[lb[0] == "goal"]; got[lb[0]] != want {
				t.Errorf("%s: %q shows %q, want %q", s, lb[1], got[lb[0]], want)
			}
		}
	}
}

func TestC07_AC3_ABriefParsedBackGivesEachFieldIdentical(t *testing.T) {
	key, want := fullContract(t, bundler(t), "C07 AC3")
	for _, s := range []string{"rest", "mcp"} {
		got := sections(briefOver(t, bundler(t), s, key))
		for _, lb := range briefLabels {
			if got[lb[0]] != want[lb[0]] {
				t.Errorf("%s: %s came back %q, want %q", s, lb[0], got[lb[0]], want[lb[0]])
			}
		}
	}
}
