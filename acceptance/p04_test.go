package acceptance_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// P-04: find existing tasks before filing (docs/requirements/producer.md). Each criterion reads
// through REST and through MCP, as an agent of its own: P-14's agent is at its write rate on CI.
// AC1's timing on 5,000 made-up tasks is internal/store/postgres's TestSearchFindsATaskAmongFiveThousand.

var (
	searchOnce   sync.Once
	searchSecret string
)

func searchFor(t *testing.T) string {
	t.Helper()
	searchOnce.Do(func() {
		caps := []string{"read", "produce"}
		_, searchSecret = agent(t, slug("p04-searcher"), caps, caps)
	})
	return searchSecret
}

// searchOver runs task.search over one surface with REST's parameters (MCP takes lists where REST
// repeats one): the refusal's code or "", the hits' keys, and the answer.
func searchOver(t *testing.T, as, surface string, args map[string]any) (string, []string, map[string]any) {
	t.Helper()
	var code string
	var out map[string]any
	if surface == "rest" {
		code, out = restSearch(t, as, args)
	} else {
		out, code = tool(t, mcpSessionAs(t, as), "task_search", args)
	}
	items, _ := out["items"].([]any)
	keys := []string{}
	for _, it := range items {
		row, _ := it.(map[string]any)
		keys = append(keys, str(row["key"]))
	}
	return code, keys, out
}

// restSearch is GET /tasks/search with args as its query, a list repeated.
func restSearch(t *testing.T, as string, args map[string]any) (string, map[string]any) {
	t.Helper()
	q := url.Values{}
	for name, v := range args {
		if list, ok := v.([]string); ok {
			q[name] = list
		} else {
			q.Set(name, fmt.Sprint(v))
		}
	}
	status, out := apiAs(t, as, http.MethodGet, "/tasks/search?"+q.Encode(), nil)
	if status != http.StatusOK {
		return str(out["code"]), out
	}
	return "", out
}

func fileFor(t *testing.T, as string, body map[string]any) string {
	t.Helper()
	code, got := apiAs(t, as, http.MethodPost, "/tasks", body)
	if code != http.StatusCreated {
		t.Fatalf("task.create %v: %d %v", body, code, got)
	}
	return str(got["key"])
}

func TestP04_AC1_APhraseFromTheTitleOrTheOwnersWordsFindsTheTaskInTheFirstTenWithinASecond(t *testing.T) {
	as := searchFor(t)
	word := strings.Fields(unique("p04"))[1]
	byTitle := fileFor(t, as, map[string]any{"title": "Cobalt pipeline " + word + " stalls on Fridays"})
	byWords := fileFor(t, as, map[string]any{"title": "Something else", "owner_words": "the nightly " + word + " export keeps timing out"})
	for _, s := range []string{"rest", "mcp"} {
		for phrase, want := range map[string]string{"cobalt pipeline " + word: byTitle, word + " export timing": byWords} {
			start := time.Now()
			code, keys, out := searchOver(t, as, s, map[string]any{"q": phrase})
			if took := time.Since(start); code != "" || !slices.Contains(keys[:min(len(keys), 10)], want) || took >= time.Second {
				t.Errorf("%s %q: %s, %v in %v; want %s in the first 10 within a second (%v)", s, phrase, code, keys, took, want, out)
			}
		}
	}
}

func TestP04_AC2_EachHitIsOneLineAndTheAnswerIsUnder4000Characters(t *testing.T) {
	as := searchFor(t)
	word := strings.Fields(unique("p04"))[1]
	for range 12 {
		fileFor(t, as, map[string]any{"title": word + " " + strings.Repeat("a long title for the budget ", 6), "project": "p04"})
	}
	for _, s := range []string{"rest", "mcp"} {
		code, keys, out := searchOver(t, as, s, map[string]any{"q": word})
		b, err := json.Marshal(out)
		if code != "" || err != nil || utf8.RuneCount(b) >= 4000 || len(keys) == 0 || out["truncated"] != true {
			t.Fatalf("%s: %s, %d characters, %d hits, truncated %v", s, code, utf8.RuneCount(b), len(keys), out["truncated"])
		}
		oneLineRows(t, out)
		if code, keys, _ := searchOver(t, as, s, map[string]any{"q": word, "limit": 12}); code != "" || len(keys) != 12 {
			t.Errorf("%s: asking for more (limit 12) gave %s %d hits", s, code, len(keys))
		}
	}
}

// oneLineRows: each hit holds its key, title, status, project and last change, none over two lines.
func oneLineRows(t *testing.T, out map[string]any) {
	t.Helper()
	items, _ := out["items"].([]any)
	for _, it := range items {
		row, _ := it.(map[string]any)
		for _, f := range []string{"key", "title", "status", "project", "updated_at"} {
			if v, ok := row[f].(string); !ok || v == "" || strings.Contains(v, "\n") {
				t.Errorf("a hit lacks %s or spans lines: %v", f, row)
			}
		}
	}
}

func TestP04_AC3_TagProjectStatusAndFiledSinceCombineWithAnd(t *testing.T) {
	as := searchFor(t)
	word := strings.Fields(unique("p04"))[1]
	since := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	want := fileFor(t, as, map[string]any{"title": word + " match", "project": "p04-in", "tags": []string{"p04-tag"}})
	fileFor(t, as, map[string]any{"title": word + " other project", "project": "p04-out", "tags": []string{"p04-tag"}})
	fileFor(t, as, map[string]any{"title": word + " no tag", "project": "p04-in"})
	closed := fileFor(t, as, map[string]any{"title": word + " closed", "project": "p04-in", "tags": []string{"p04-tag"}})
	if code, body := apiAs(t, as, http.MethodPost, "/tasks/"+closed+"/close", map[string]any{"reason": "P04 AC3"}); code != http.StatusOK {
		t.Fatalf("task.close: %d %v", code, body)
	}
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	for _, s := range []string{"rest", "mcp"} {
		tags := any([]string{"p04-tag"})
		args := map[string]any{"q": word, "project": "p04-in", "status": "inbox", "created_after": since, "tag": tags}
		if s == "mcp" {
			args = map[string]any{"q": word, "project": []string{"p04-in"}, "status": []string{"inbox"}, "created_after": since, "tags": tags}
		}
		if code, keys, _ := searchOver(t, as, s, args); code != "" || !slices.Equal(keys, []string{want}) {
			t.Errorf("%s: %s %v, want only %s", s, code, keys, want)
		}
		args["created_after"] = later
		if code, keys, _ := searchOver(t, as, s, args); code != "" || len(keys) != 0 {
			t.Errorf("%s: filed since a later time: %s %v, want none", s, code, keys)
		}
	}
}

func TestP04_AC4_ASearchThatMatchesNothingSaysSoAndIsNotAnError(t *testing.T) {
	as := searchFor(t)
	for _, s := range []string{"rest", "mcp"} {
		code, keys, out := searchOver(t, as, s, map[string]any{"q": "zirconium " + strings.Fields(unique("p04"))[1]})
		if items, ok := out["items"].([]any); code != "" || len(keys) != 0 || !ok || items == nil {
			t.Errorf("%s: %s %v; want an empty list of items, not an error", s, code, out)
		}
	}
}

func TestP04_AC5_AMalformedFilterIsRefusedNamingIt(t *testing.T) {
	as := searchFor(t)
	for _, s := range []string{"rest", "mcp"} {
		for name, bad := range map[string]any{"status": "nope", "created_after": "monday"} {
			args := map[string]any{"q": "cobalt", name: bad}
			if s == "mcp" && name == "status" {
				args[name] = []string{"nope"}
			}
			code, _, out := searchOver(t, as, s, args)
			b, _ := json.Marshal(out) //nolint:errchkjson // a decoded answer encodes again
			if code == "" || !strings.Contains(string(b), `"`+name+`"`) {
				t.Errorf("%s %s=%v: %s %s; want a refusal naming %s", s, name, bad, code, b, name)
			}
		}
	}
}
