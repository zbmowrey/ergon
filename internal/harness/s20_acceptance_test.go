package harness_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
)

// S-20 across phase 4's writes (W4-13): no token and no owner's words in a log line, an answer or an
// event, and no real-looking token in any fixture. The whole catalogue is the no-leak suite's
// (tests/feature/noleak_test.go); these run phase 4's own writes on both surfaces.

// leakWords is made-up owner's text, marked so a log line or an answer holding it can be found.
const leakWords = "Ask Mira about the heron-ledger before Friday"

// lineSink collects what the default logger writes while a test runs.
type lineSink struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lineSink) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lineSink) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// captureLogs makes a debug JSON logger the default for the test, as App.Run does when Ergon is
// served, and returns what it wrote.
func captureLogs(t *testing.T) *lineSink {
	t.Helper()
	sink := &lineSink{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(sink, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return sink
}

// phaseFour makes phase 4's writes with the owner's words in every text field, accepted and
// refused (wrong types, a token that is not one, a body that is no JSON on REST), and returns what
// came back and the events they wrote, as text, with the secrets used.
func phaseFour(t *testing.T, c asking) (answers string, secrets []string) {
	t.Helper()
	worker := c.worker()
	secrets = []string{worker, c.owner, c.token}
	var all []string
	keep := func(o outcome, got map[string]any) {
		b, _ := json.Marshal(got) //nolint:errchkjson // plain test values
		all = append(all, string(b), o.Code)
	}
	task := c.ready(leakWords, "opus", domain.Input{"goal": leakWords})
	_, got := c.s.ask(t, worker, claimCall(map[string]any{"task": task.Key}, c.key()))
	keep(outcome{}, got)
	id, _ := at(got, "attempt", "id").(string)
	if id == "" {
		t.Fatalf("the claim of the marked task: %v", got)
	}
	for _, w := range []call{
		commentCall(task.Key, map[string]any{"kind": "tried", "body": leakWords}, c.key()),
		questionCall(task.Key, map[string]any{"body": leakWords, "blocking": false, "recommendation": leakWords}, c.key()),
		commentCall(task.Key, map[string]any{"kind": 7, "body": leakWords}, c.key()),
		questionCall(task.Key, map[string]any{"body": []any{leakWords}}, c.key()),
		{op: ops.OpAttemptHeartbeat, method: http.MethodPost, path: "/attempts/" + id + "/heartbeat", body: jsonBody(map[string]any{"progress_note": leakWords}), args: map[string]any{"attempt": id, "progress_note": leakWords}, key: c.key()},
		finishCall(id, c.key(), func() map[string]any {
			r := result("done")
			r["summary"] = leakWords
			r["reason"] = leakWords
			return r
		}()),
	} {
		tokens := []string{worker, c.token}
		if c.s.name == domain.SurfaceAPI { // an MCP session does not open with a token that is not one
			tokens = append(tokens, "ergon_"+leakWords)
		}
		for _, token := range tokens {
			keep(c.s.ask(t, token, w))
		}
	}
	events, err := json.Marshal(c.events(task.Key)) //nolint:musttag // a test reading every field
	if err != nil {
		t.Fatal(err)
	}
	all = append(all, string(events))
	return strings.Join(all, "\n"), secrets
}

// S-20 criterion 1: a call that carries a token leaves it in no log line, answer, refusal or event.
func TestS20_AC1_NoTokenInALogLineAnAnswerOrAnEventOfPhaseFourWrites(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		logs := captureLogs(t)
		answers, secrets := phaseFour(t, c)
		for _, s := range secrets {
			if len(s) < 16 { // the environment token is a short word, not a secret
				continue
			}
			if strings.Contains(logs.String(), s) || strings.Contains(answers, s) {
				t.Errorf("a token of %d characters is in a log line, an answer or an event", len(s))
			}
		}
		// The check can fail: a line that prints a token is found.
		canary := captureLogs(t)
		slog.Info("planted", "token", secrets[0])
		if !strings.Contains(canary.String(), secrets[0]) {
			t.Fatal("the planted token was not found in the log")
		}
	})
}

// S-20 criterion 2: a log line about a task names its key, not its text; the owner's words are in
// no line of phase 4's writes.
func TestS20_AC2_NoOwnersWordsInALogLineOfPhaseFourWrites(t *testing.T) {
	onBothAsking(t, func(t *testing.T, c asking) {
		logs := captureLogs(t)
		phaseFour(t, c)
		if strings.Contains(logs.String(), "heron-ledger") {
			t.Errorf("the owner's words are in a log line: %s", logs.String())
		}
		canary := captureLogs(t)
		slog.Info("planted", "title", leakWords)
		if !strings.Contains(canary.String(), "heron-ledger") {
			t.Fatal("the planted words were not found in the log")
		}
	})
}

// tokenShape finds what looks like a token: the prefix, 43 characters, an underscore and a checksum.
var tokenShape = regexp.MustCompile(`ergon_[A-Za-z0-9_-]{43}_[A-Za-z0-9]{6}`)

// wellFormedTokens are the strings in text that have the token format and a good checksum.
func wellFormedTokens(text string) []string {
	return slices.DeleteFunc(tokenShape.FindAllString(text, -1), func(s string) bool { return !domain.SecretWellFormed(s) })
}

// S-20 criterion 3: every fixture is made up; no file in the repository holds a real-looking token
// (one with the format and a good checksum), and the scan finds a token planted in a scratch file.
// The secret scanner itself (betterleaks, E3) is run by just secrets and shown by just gates-selftest.
func TestS20_AC3_NoFixtureHoldsATokenAndAPlantedOneIsFound(t *testing.T) {
	planted := domain.NewSecret([32]byte{0x20, 0x13})
	if got := wellFormedTokens("a fixture: " + planted); len(got) != 1 || got[0] != planted {
		t.Fatalf("the scan did not find a planted token: %v", got)
	}
	if got := wellFormedTokens("ergon_" + strings.Repeat("A", 43) + "_AAAAAA"); len(got) != 0 {
		t.Fatalf("a made-up shape without a good checksum was taken for a token: %v", got)
	}
	root := repoRoot(t)
	scanned := scanTokens(t, root)
	if scanned < 100 {
		t.Errorf("only %d files scanned", scanned)
	}
}

// repoRoot is the directory with go.mod above the test's.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test")
		}
		dir = parent
	}
}

// scanTokens fails t for each file under root that holds a well-formed token, and counts the files read.
func scanTokens(t *testing.T, root string) int {
	t.Helper()
	scanned := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "node_modules" || n == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		b, err := os.ReadFile(path) //nolint:gosec // a path walked under the repository root
		if err != nil {
			return err
		}
		scanned++
		for _, s := range wellFormedTokens(string(b)) {
			t.Errorf("%s holds a token (%d characters)", path, len(s))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return scanned
}
