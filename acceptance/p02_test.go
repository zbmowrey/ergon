package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// P-02: retry a filing without creating a duplicate (docs/requirements/producer.md). Each
// criterion runs through REST and through MCP, which share one key space per actor (05#5.3).

// answer is what came back over REST: the status, the headers and the decoded body.
type answer struct {
	status int
	header http.Header
}

// fileRaw sends a filing over REST with the key and the client's own deadline, and returns the
// answer, or the error the client saw when no answer came.
func fileRaw(base string, fields map[string]any, key string, timeout time.Duration) (*answer, map[string]any, error) {
	b, err := json.Marshal(fields)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v1/tasks", bytes.NewReader(b))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = res.Body.Close() }()
	a := &answer{status: res.StatusCode, header: res.Header}
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return a, nil, err
	}
	return a, out, nil
}

func TestP02_AC1_TheSameFilingWithItsKeyAnswersTheFirstTaskAndFilesNoSecond(t *testing.T) {
	for _, s := range surfaces(t) {
		t.Run(s.name, func(t *testing.T) {
			before := highWater(t)
			key := unique("p02-ac1-" + s.name)
			fields := map[string]any{"title": unique("P02 AC1"), "owner_words": "file this once"}
			first, again := s.file(t, fields, key), s.file(t, fields, key)
			if first.code != "" || again.id != first.id || again.version != first.version || again.eventSeq != first.eventSeq {
				t.Fatalf("the retry did not answer the first task: %+v then %+v", first, again)
			}
			if n := len(eventsOf(t, before, first.id)); n != 1 {
				t.Errorf("%d events after a filing and its retry, want 1", n)
			}
		})
	}
	// Over REST the replay says so, and keeps the first answer's status, id and key.
	key, fields := unique("p02-ac1-header"), map[string]any{"title": unique("P02 AC1 header")}
	res1, first, err1 := fileRaw(baseURL, fields, key, 10*time.Second)
	res2, again, err2 := fileRaw(baseURL, fields, key, 10*time.Second)
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	if res1.status != http.StatusCreated || res2.status != http.StatusCreated || again["id"] != first["id"] || again["key"] != first["key"] {
		t.Errorf("REST: %d %v, then %d %v; want 201 twice with the same id and key", res1.status, first, res2.status, again)
	}
	if res1.header.Get("Idempotent-Replay") != "" || res2.header.Get("Idempotent-Replay") != "true" {
		t.Errorf("Idempotent-Replay: %q then %q; want none, then true", res1.header.Get("Idempotent-Replay"), res2.header.Get("Idempotent-Replay"))
	}
}

func TestP02_AC2_TheSameKeyWithAnotherBodyIsAConflictAndChangesNothing(t *testing.T) {
	for _, s := range surfaces(t) {
		t.Run(s.name, func(t *testing.T) {
			key := unique("p02-ac2-" + s.name)
			first := s.file(t, map[string]any{"title": unique("P02 AC2")}, key)
			if first.code != "" {
				t.Fatalf("task.create refused: %s", first.code)
			}
			before := highWater(t)
			if other := s.file(t, map[string]any{"title": unique("P02 AC2 other")}, key); other.code != "idempotency_conflict" {
				t.Errorf("the same key with another title: %+v, want idempotency_conflict", other)
			}
			if after := highWater(t); after != before {
				t.Errorf("%d events written by the conflict; want none", after-before)
			}
			if status, task := api(t, http.MethodGet, "/tasks/"+first.id, nil, ""); status != http.StatusOK || num(task["version"]) != 1 {
				t.Errorf("the first task after the conflict: %d, version %v; want it unchanged", status, task["version"])
			}
		})
	}
}

// TestP02_AC3_DownOrTimedOutIsNotARefusalAndTheRetryFilesOnce: an Ergon that is not there, or an
// answer that does not come in time, reaches the client as an error with no answer, never as a
// refusal (04#10, "Telling down from refused"). Retried with the same key until an answer comes,
// the filing exists exactly once. Ergon stopping in mid-call leaving nothing half-written is
// TestAStoppedCallLeavesNoHalfWrittenTask, on PostgreSQL (internal/store/postgres).
func TestP02_AC3_DownOrTimedOutIsNotARefusalAndTheRetryFilesOnce(t *testing.T) {
	down, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := "http://" + down.Addr().String()
	_ = down.Close() // nothing listens there now
	key, title := unique("p02-ac3"), unique("P02 AC3")
	fields := map[string]any{"title": title}
	if res, _, err := fileRaw(gone, fields, key, 2*time.Second); err == nil || res != nil {
		t.Fatalf("an Ergon that is down answered %v", res)
	}
	before := highWater(t)
	loseAnswers(t, fields, key)
	id := retryUntilFiled(t, fields, key)
	var creates int
	for _, e := range eventsAfter(t, before, 200) {
		if e["action"] == "task.create" && hasChange(e, "title", nil, title) {
			creates++
			if e["task_id"] != id {
				t.Errorf("a second task %v was filed beside %s", e["task_id"], id)
			}
		}
	}
	if creates != 1 {
		t.Errorf("%d tasks filed by one filing and its retries; want 1", creates)
	}
}

// loseAnswers sends the filing with deadlines too short for its answer: some calls never arrive,
// some commit unseen. Each ends in a timeout, or in an answer that is not a refusal.
func loseAnswers(t *testing.T, fields map[string]any, key string) {
	t.Helper()
	for ms := 1; ms <= 64; ms *= 2 {
		res, body, err := fileRaw(baseURL, fields, key, time.Duration(ms)*time.Millisecond)
		var timeout net.Error
		switch {
		case err != nil && !errors.As(err, &timeout) && !errors.Is(err, context.DeadlineExceeded):
			t.Fatalf("a deadline of %d ms: %v; want a timeout", ms, err)
		case err == nil && res.status >= 400 && res.status != http.StatusConflict:
			t.Fatalf("a deadline of %d ms: %d %v; a refusal", ms, res.status, body)
		}
	}
}

// retryUntilFiled sends the filing with its key until Ergon answers it, waiting out a call with
// the same key still running (409 idempotency_in_progress, Retry-After), and returns the task's id.
func retryUntilFiled(t *testing.T, fields map[string]any, key string) string {
	t.Helper()
	for range 20 {
		res, body, err := fileRaw(baseURL, fields, key, 10*time.Second)
		switch {
		case err != nil:
			t.Fatalf("the retry: %v", err)
		case res.status == http.StatusCreated:
			return str(body["id"])
		case res.status == http.StatusConflict && body["code"] == "idempotency_in_progress":
			after, _ := strconv.Atoi(res.header.Get("Retry-After"))
			time.Sleep(time.Duration(after) * time.Second)
		default:
			t.Fatalf("the retry: %d %v", res.status, body)
		}
	}
	t.Fatal("the key stayed in flight for 20 retries")
	return ""
}
