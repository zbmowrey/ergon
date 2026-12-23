package mcp_test

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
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
