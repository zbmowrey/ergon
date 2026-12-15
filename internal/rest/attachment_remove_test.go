package rest_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/harness"
	"github.com/zbmowrey/ergon/internal/rest"
	"github.com/zbmowrey/ergon/internal/transport"
)

// TestAttachmentRemoveHidesAndKeepsTheBytesForAdmin (02#9, 04#9): a removed file leaves the default
// list, a second removal changes nothing, and its bytes are the owner's (admin) to read only.
func TestAttachmentRemoveHidesAndKeepsTheBytesForAdmin(t *testing.T) {
	h := harness.NewCore(t)
	agent := api{t: t, h: rest.New(h.Core, cfg)}
	owner := api{t: t, h: rest.New(h.Core, transport.Config{Token: "t", Actor: domain.OwnerActorID()})}
	agent.do(http.MethodPost, "/api/v1/tasks", "application/json", strings.NewReader(`{"title":"One"}`))
	id := decode(t, agent.do(http.MethodPost, "/api/v1/tasks/ERG-1/attachments/upload?file_name=a.txt", "", strings.NewReader("hello")))["id"].(string) //nolint:forcetypeassert // the test reads its own answer
	for range 2 {
		if res := agent.do(http.MethodPost, "/api/v1/attachments/"+id+"/remove", "", nil); res.StatusCode != http.StatusOK || decode(t, res)["removed_at"] == nil {
			t.Fatalf("remove: %d %s", res.StatusCode, res.Body)
		}
	}
	if items, _ := decode(t, agent.do(http.MethodGet, "/api/v1/tasks/ERG-1/attachments", "", nil))["items"].([]any); len(items) != 0 {
		t.Errorf("the default list holds a removed file: %v", items)
	}
	content := "/api/v1/attachments/" + id + "/content"
	if res := agent.do(http.MethodGet, content, "", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("an agent read a removed file's bytes: %d", res.StatusCode)
	}
	if res := owner.do(http.MethodGet, content, "", nil); res.StatusCode != http.StatusOK || string(res.Body) != "hello" {
		t.Errorf("the owner's read: %d %s", res.StatusCode, res.Body)
	}
}
