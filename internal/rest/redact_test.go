package rest_test

import (
	"net/http"
	"strings"
	"testing"
)

// TestARedactedFileIsGone: admin.redact of a file's content answers the redaction, and its
// download is then 410 redacted (04#9, E-7).
func TestARedactedFileIsGone(t *testing.T) {
	a := asOwner(t)
	a.do(http.MethodPost, "/api/v1/tasks", "application/json", strings.NewReader(`{"title":"One"}`))
	up := decode(t, a.do(http.MethodPost, "/api/v1/tasks/ERG-1/attachments/upload?file_name=notes.txt", "", strings.NewReader("a secret")))
	id, _ := up["id"].(string)
	got := decode(t, a.do(http.MethodPost, "/api/v1/admin/redact", "application/json",
		strings.NewReader(`{"entity":"attachment","id":"`+id+`","field":"content","reason":"pasted by mistake"}`)))
	if got["field"] != "content" || got["id"] != id {
		t.Fatalf("admin.redact answered %v", got)
	}
	res := a.do(http.MethodGet, "/api/v1/attachments/"+id+"/content", "", nil)
	if res.StatusCode != http.StatusGone || !strings.Contains(string(res.Body), `"code":"redacted"`) || strings.Contains(string(res.Body), "a secret") {
		t.Errorf("download of a redacted file: %d %s", res.StatusCode, res.Body)
	}
}
