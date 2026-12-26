package mcp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/mcp"
)

// Text no store can hold, or that decoding would change, is a tool's refusal that names the
// argument, on a read as on a write (ERG-1784).
func TestMCPRefusesUnstorableText(t *testing.T) {
	cs := ownerSession(t)
	bs := string(rune(92))
	nul, lone := bs+"u0000", bs+"ud800"
	pair := bs + "ud83d" + bs + "ude80"
	calls := 0
	call := func(tool, args string) string {
		if tool == "task_create" || tool == "comment_add" || tool == "attachment_upload" {
			calls++
			args = `{"idempotency_key":"k` + strconv.Itoa(calls) + `",` + args[1:]
		}
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: json.RawMessage(args)})
		if err != nil {
			return "error: " + err.Error()
		}
		b, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			return "ok " + string(b)
		}
		return string(b)
	}
	if got := call("task_create", `{"title":"t `+pair+" "+bs+lone+`"}`); !strings.HasPrefix(got, "ok ") {
		t.Fatalf("a whole pair and an escaped backslash: %s", got)
	}
	if got := call("attachment_upload", `{"task":"ERG-1","file_name":"a.txt","text":"a`+nul+`b"}`); !strings.HasPrefix(got, "ok ") {
		t.Errorf("a file's text may hold a NUL: %s", got)
	}
	for _, c := range []struct{ tool, args, field string }{
		{"task_get", `{"task":"a` + nul + `"}`, "task"},
		{"task_list", `{"project":"a` + nul + `"}`, "project"},
		{"task_list", `{"project":"a` + lone + `"}`, "project"},
		{"task_search", `{"q":"a` + nul + `"}`, "q"},
		{"comment_list", `{"task":"ERG-1","kinds":["a` + nul + `"]}`, "kinds"},
		{"task_create", `{"title":"a` + lone + `"}`, "title"},
		{"comment_add", `{"task":"ERG-1","body":"a` + lone + `"}`, "body"},
		{"task_create", `{"title":"t","custom":{"k":"` + lone + `"}}`, "custom"},
	} {
		got := call(c.tool, c.args)
		if !strings.Contains(got, `"code":"validation_failed"`) || !strings.Contains(got, `"field":"`+c.field+`"`) || !strings.Contains(got, `"code":"malformed"`) {
			t.Errorf("%s %s: %s", c.tool, c.args, got)
		}
	}
}

// file_task gives the owner's words back as sent or refuses them: decoding would turn half of a
// surrogate pair into U+FFFD, and a prompt has a size (ERG-1794). The SDK's client cannot send half
// a pair, so the bodies are written by hand.
func TestFileTaskKeepsTheWordsOrRefusesThem(t *testing.T) {
	h := harness.NewCore(t)
	srv := httptest.NewServer(mcp.New(h.Core, agentConfig(t, h)))
	t.Cleanup(srv.Close)
	bs, replacement := string(rune(92)), string(rune(0xfffd))
	for _, c := range []struct{ words, want string }{
		{"a" + bs + "ud800", `"field":"words"`},
		{bs + "udc00 b", `"field":"words"`},
		{"a" + string([]byte{0xff}), `"code":-32602`},
		{strings.Repeat("x", 33<<10), `"code":"too_long"`},
		{"a" + bs + "ufffd", "a" + replacement},
		{"a" + replacement, "a" + replacement},
		{bs + "ud83d" + bs + "ude80", string(rune(0x1f680))},
		{bs + bs + "ud800", bs + bs + "ud800"},
	} {
		body := `{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"file_task","arguments":{"words":"` + c.words + `"}}}`
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for name, value := range map[string]string{
			"Authorization": "Bearer " + agentToken, "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
			"Mcp-Protocol-Version": "2025-11-25",
		} {
			req.Header.Set(name, value)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil || !strings.Contains(string(got), c.want) || strings.HasPrefix(c.want, `"`) != strings.Contains(string(got), `"code":-32602`) {
			t.Errorf("%.30q: %v %.400s", c.words, err, got)
		}
	}
}

// custom's numbers reach the core as written, not as float64, alone, in an update and in a batch
// (ERG-1794).
func TestMCPKeepsCustomNumbersAsWritten(t *testing.T) {
	cs := ownerSession(t)
	custom := `{"a":2,"k":[9007199254740993,1e-16000]}`
	for i, c := range []struct{ tool, args string }{
		{"task_create", `{"idempotency_key":"n1","title":"t","custom":` + custom + `}`},
		{"task_create_batch", `{"idempotency_key":"n2","items":[{"local_name":"a","title":"t","effort":3.0,"custom":` + custom + `}]}`},
		{"task_update", `{"idempotency_key":"n3","task":"ERG-1","expected_version":1,"custom":{"n":` + custom + `}}`},
	} {
		res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: c.tool, Arguments: json.RawMessage(c.args)})
		if err != nil || res.IsError {
			t.Fatalf("%s: %v %+v", c.tool, err, res)
		}
		text, _ := call(t, cs, "task_get", map[string]any{"task": "ERG-" + strconv.Itoa(i%2+1)}).Content[0].(*sdk.TextContent)
		if text == nil || !strings.Contains(text.Text, custom) {
			t.Errorf("%s: %+v", c.tool, text)
		}
	}
	again := `{"idempotency_key":"n1","custom":{ "k":[9007199254740993, 1e-16000], "a":2 },"title":"t"}`
	if res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "task_create", Arguments: json.RawMessage(again)}); err != nil || res.IsError {
		t.Errorf("a retry spelled otherwise is another call: %v %+v", err, res)
	}
	if res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "task_create_batch", Arguments: json.RawMessage(`{"idempotency_key":"n5","items":[1]}`)}); err != nil || !res.IsError {
		t.Errorf("a batch of numbers is taken: %v", err)
	}
	big := `{"idempotency_key":"n4","title":"t","custom":{"k":[1e300` + strings.Repeat(",1e300", 99) + `]}}`
	if res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "task_create", Arguments: json.RawMessage(big)}); err != nil || !res.IsError {
		t.Errorf("a custom that reads back past its limit is taken: %v", err)
	}
}
