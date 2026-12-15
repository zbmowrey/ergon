package acceptance_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// S-06 black-box: the owner redacts a task's field, a comment and a file, in the record and in
// every event that held them (E-7); the redaction is an event with who, when and why, without the
// content; an actor without admin is refused. REST only: admin.redact is not on MCP (MCP-16).

const redactedMarker = "[redacted]"

// redactable files a task holding the secret in its description, a comment and a file, and
// returns the task's key, the comment's id and the file's id.
func redactable(t *testing.T, secret string) (string, string, string) {
	t.Helper()
	task := taskFor(t, "S06")
	if status, body := apiAs(t, attacher(t), http.MethodPatch, "/tasks/"+task, map[string]any{"description": secret, "expected_version": 1}); status != http.StatusOK {
		t.Fatalf("task.update: %d %v", status, body)
	}
	status, cm := apiAs(t, attacher(t), http.MethodPost, "/tasks/"+task+"/comments", map[string]any{"body": secret})
	if status != http.StatusCreated {
		t.Fatalf("comment.add: %d %v", status, cm)
	}
	file, _ := attach(t, "rest", task, "notes.txt", secret)
	return task, str(cm["id"]), str(file["id"])
}

func redact(t *testing.T, bearer, entity, id, field string) (int, map[string]any) {
	t.Helper()
	return apiAs(t, bearer, http.MethodPost, "/admin/redact", map[string]any{"entity": entity, "id": id, "field": field, "reason": "pasted by mistake"})
}

// downloadStatus is the status of REST's download of a file, read as the owner.
func downloadStatus(t *testing.T, id string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+"/api/v1/attachments/"+id+"/content", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	return res.StatusCode, readAll(t, res.Body)
}

func TestS06_AC1_S06_AC2_RedactedContentLeavesTheRecordAndEveryEvent(t *testing.T) {
	secret := unique("s06-secret-hunter2")
	task, comment, file := redactable(t, secret)
	before := highWater(t)
	for _, r := range [][3]string{{"task", task, "description"}, {"comment", comment, "body"}, {"attachment", file, "content"}} {
		status, body := redact(t, token, r[0], r[1], r[2])
		if status != http.StatusOK || body["field"] != r[2] || num(body["event_seq"]) <= float64(before) {
			t.Fatalf("admin.redact %v: %d %v", r, status, body)
		}
	}
	_, got := api(t, http.MethodGet, "/tasks/"+task, nil, "")
	_, comments := api(t, http.MethodGet, "/tasks/"+task+"/comments", nil, "")
	_, history := api(t, http.MethodGet, "/tasks/"+task+"/history?limit=200", nil, "")
	if got["description"] != redactedMarker || !strings.Contains(toJSON(t, comments), redactedMarker) {
		t.Errorf("the record after redaction: %v; comments %v", got["description"], comments)
	}
	if strings.Contains(toJSON(t, got), secret) || strings.Contains(toJSON(t, comments), secret) || strings.Contains(toJSON(t, history), secret) {
		t.Errorf("the content is still in the task, its comments or its history")
	}
	if status, body := downloadStatus(t, file); status != http.StatusGone || !strings.Contains(body, `"redacted"`) || strings.Contains(body, secret) {
		t.Errorf("download of a redacted file: %d %s", status, body)
	}
	if n := redactionEvents(t, before, secret); n != 3 {
		t.Errorf("%d redaction events; want one per redaction", n)
	}
}

// redactionEvents counts the admin.redact events after seq, failing any that does not say who,
// when and why, or that holds the secret.
func redactionEvents(t *testing.T, seq int64, secret string) int {
	t.Helper()
	n := 0
	for _, e := range eventsAfter(t, seq, 100) {
		if e["action"] != "admin.redact" {
			continue
		}
		n++
		if e["reason"] != "pasted by mistake" || str(e["actor"]) == "" || str(e["occurred_at"]) == "" || strings.Contains(toJSON(t, e), secret) {
			t.Errorf("a redaction's event does not say who, when and why, or holds the content: %v", e)
		}
	}
	return n
}

func TestS06_AC3_AnActorWithoutAdminIsRefused(t *testing.T) {
	secret := unique("s06-not-admin")
	task, _, _ := redactable(t, secret)
	before := highWater(t)
	if status, body := redact(t, attacher(t), "task", task, "description"); status != http.StatusForbidden || body["code"] != "forbidden" {
		t.Errorf("admin.redact without admin: %d %v", status, body)
	}
	if _, got := api(t, http.MethodGet, "/tasks/"+task, nil, ""); got["description"] != secret || highWater(t) != before {
		t.Errorf("a refused redaction changed something: %v", got["description"])
	}
}
