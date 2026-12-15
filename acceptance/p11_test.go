package acceptance_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// P-11: attach a file (docs/requirements/producer.md; 02#9, 04#9, 05#10). Each criterion runs
// through REST and MCP as an agent of its own, but the cut-off upload: MCP carries a file inside
// one JSON message, and a message cut off is no call.

var (
	attacherOnce   sync.Once
	attacherSecret string
)

func attacher(t *testing.T) string {
	t.Helper()
	attacherOnce.Do(func() {
		_, attacherSecret = agent(t, slug("p11-attacher"), []string{"read", "produce"}, []string{"read", "produce"})
	})
	return attacherSecret
}

// upload sends body to REST's upload as the attacher, declaring length bytes: the status and the
// answer, or status 0 when the request failed.
func upload(t *testing.T, task, name string, body io.Reader, length int64) (int, map[string]any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/tasks/"+task+"/attachments/upload?file_name="+url.QueryEscape(name), body)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = length
	req.Header.Set("Authorization", "Bearer "+attacher(t))
	req.Header.Set("Idempotency-Key", freshKey())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil
	}
	defer func() { _ = res.Body.Close() }()
	var out map[string]any
	_ = jsonInto(readAll(t, res.Body), &out)
	return res.StatusCode, out
}

func readAll(t *testing.T, r io.Reader) string {
	t.Helper()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// attach stores text as a file over one surface: the attachment and whether the task held it already.
func attach(t *testing.T, surface, task, name, text string) (map[string]any, bool) {
	t.Helper()
	if surface == "rest" {
		status, out := upload(t, task, name, strings.NewReader(text), int64(len(text)))
		if status != http.StatusCreated && status != http.StatusOK {
			t.Fatalf("upload: %d %v", status, out)
		}
		return out, status == http.StatusOK
	}
	out, code := tool(t, mcpSessionAs(t, attacher(t)), "attachment_upload", map[string]any{"task": task, "file_name": name, "text": text})
	if code != "" {
		t.Fatalf("attachment_upload: %s %v", code, out)
	}
	row, _ := out["attachment"].(map[string]any)
	return row, out["deduplicated"] == true
}

// filesOf are the files a task lists over one surface.
func filesOf(t *testing.T, surface, task string) []any {
	t.Helper()
	if surface == "rest" {
		status, page := apiAs(t, attacher(t), http.MethodGet, "/tasks/"+task+"/attachments?kind=file", nil)
		if status != http.StatusOK {
			t.Fatalf("attachment.list: %d %v", status, page)
		}
		items, _ := page["items"].([]any)
		return items
	}
	page, code := tool(t, mcpSessionAs(t, attacher(t)), "attachment_list", map[string]any{"task": task, "kind": "file"})
	if code != "" {
		t.Fatalf("attachment_list: %s %v", code, page)
	}
	items, _ := page["items"].([]any)
	return items
}

// readBack is a file's bytes as one surface reads them.
func readBack(t *testing.T, surface, id string) string {
	t.Helper()
	if surface == "mcp" {
		out, code := tool(t, mcpSessionAs(t, attacher(t)), "attachment_download", map[string]any{"attachment": id})
		if code != "" {
			t.Fatalf("attachment_download: %s %v", code, out)
		}
		return str(out["text"])
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+"/api/v1/attachments/"+id+"/content", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+attacher(t))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	return readAll(t, res.Body)
}

// taskFor files a task as the attacher and returns its key.
func taskFor(t *testing.T, title string) string {
	t.Helper()
	code, task := createAs(t, attacher(t), "rest", map[string]any{"title": unique(title)})
	if code != "" {
		t.Fatalf("task.create: %s %v", code, task)
	}
	return str(task["key"])
}

func TestP11_AC1_AFileIsListedWithItsFieldsAndReadsBackTheSame(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		task, text := taskFor(t, "P11 AC1"), unique("P11 AC1 a log line")+"\n"
		row, _ := attach(t, s, task, "run.log", text)
		sum := sha256.Sum256([]byte(text))
		files := filesOf(t, s, task)
		got, _ := files[0].(map[string]any)
		if len(files) != 1 || got["file_name"] != "run.log" || !strings.HasPrefix(str(got["media_type"]), "text/plain") ||
			num(got["size_bytes"]) != float64(len(text)) || got["sha256"] != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: the task lists %v", s, files)
		}
		if back := readBack(t, s, str(row["id"])); back != text {
			t.Errorf("%s: read back %q, want %q", s, back, text)
		}
	}
}

func TestP11_AC2_AFileOverTheLimitIsRefusedNamingItAndNothingIsStored(t *testing.T) {
	task := taskFor(t, "P11 AC2")
	const over = 25_000_001
	status, out := upload(t, task, "big.bin", io.LimitReader(zeros{}, over), over)
	if status != http.StatusRequestEntityTooLarge || out["code"] != "limit_exceeded" || str(out["limit"]) == "" || num(out["max"]) != 25_000_000 {
		t.Errorf("rest: %d %v", status, out)
	}
	if out, code := tool(t, mcpSessionAs(t, attacher(t)), "attachment_upload", map[string]any{"task": task, "file_name": "big.txt", "text": strings.Repeat("a", 256<<10+1)}); code != "limit_exceeded" {
		t.Errorf("mcp: %s %v", code, out)
	}
	if files := filesOf(t, "rest", task); len(files) != 0 {
		t.Errorf("a refused file was stored: %v", files)
	}
}

func TestP11_AC3_TheSameFileTwiceIsStoredOnce(t *testing.T) {
	for _, s := range []string{"rest", "mcp"} {
		task, text := taskFor(t, "P11 AC3"), unique("P11 AC3 the same bytes")
		first, dup := attach(t, s, task, "a.txt", text)
		second, again := attach(t, s, task, "b.txt", text)
		if dup || !again || second["id"] != first["id"] || len(filesOf(t, s, task)) != 1 {
			t.Errorf("%s: first %v (duplicate %v), second %v (duplicate %v)", s, first, dup, second, again)
		}
	}
}

func TestP11_AC4_AnUploadCutOffPartWayListsNothing(t *testing.T) {
	task := taskFor(t, "P11 AC4")
	if status, out := upload(t, task, "cut.log", strings.NewReader("only part of it"), 1000); status == http.StatusCreated || status == http.StatusOK {
		t.Errorf("a cut-off upload was taken: %d %v", status, out)
	}
	if files := filesOf(t, "rest", task); len(files) != 0 {
		t.Errorf("a cut-off upload is listed: %v", files)
	}
}

// S-10 criterion 3 (05#10.2): a file over 1 MB that is not text is not sent over MCP; the refusal
// names REST's route for its bytes.
func TestS10_AC3_AFileOver1MBIsFetchedOverREST(t *testing.T) {
	task := taskFor(t, "S10 AC3")
	const size = 1<<20 + 1
	status, row := upload(t, task, "big.bin", io.LimitReader(zeros{}, size), size)
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %v", status, row)
	}
	out, code := tool(t, mcpSessionAs(t, attacher(t)), "attachment_download", map[string]any{"attachment": row["id"]})
	if code != "limit_exceeded" || !strings.Contains(toJSON(t, out), "/api/v1/attachments/"+str(row["id"])+"/content") {
		t.Errorf("attachment_download of %d bytes: %s %v", size, code, out)
	}
}
