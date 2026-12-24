package tests

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/webtest"
)

// Lines is a log sink safe for the server's goroutines.
type Lines struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *Lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// All is every line written so far, each one JSON object.
func (l *Lines) All(t testing.TB) []map[string]any {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(l.buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("a log line is not one JSON object: %q", line)
		}
		out = append(out, m)
	}
	return out
}

// Decode is the JSON object res holds.
func Decode(t testing.TB, res *webtest.Response) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		t.Fatalf("the answer is not JSON (%d): %.200q", res.Status, res.Body)
	}
	return out
}

// FreshKey is a new idempotency key, unlike any other.
func FreshKey() string { return "feature-" + rand.Text() }
