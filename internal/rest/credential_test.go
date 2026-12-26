package rest_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

const issueBody = `{"actor":"agent-1","name":"laptop","scopes":["read","consume"],"reason":"new worker"}`

func TestCredentialRoutes(t *testing.T) {
	a := asOwner(t)
	issued := decode(t, a.do(http.MethodPost, "/api/v1/credentials", "application/json", strings.NewReader(issueBody)))
	secret, _ := issued["secret"].(string)
	if !domain.SecretWellFormed(secret) || issued["prefix"] != secret[:12] || issued["secret_hash"] != nil || issued["name"] != "laptop" {
		t.Fatalf("credential.issue answered %v", issued)
	}
	id, _ := issued["id"].(string)
	items, _ := decode(t, a.do(http.MethodGet, "/api/v1/credentials", "", nil))["items"].([]any)
	at := slices.IndexFunc(items, func(i any) bool { c, _ := i.(map[string]any); return c["id"] == id })
	if len(items) != 2 || at < 0 { // the owner's own sign-in is the other
		t.Fatalf("credential.list answered %v", items)
	}
	if listed, _ := items[at].(map[string]any); listed["secret"] != nil || listed["secret_hash"] != nil {
		t.Errorf("credential.list answered %v", items)
	}
	for i, c := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/credentials", issueBody, http.StatusConflict},
		{http.MethodPost, "/credentials", `{"actor":"agent-1","name":"x","scopes":["admin"]}`, http.StatusUnprocessableEntity},
		{http.MethodPost, "/credentials", `{"actor":"system","name":"x","scopes":["read"]}`, http.StatusUnprocessableEntity},
		{http.MethodPost, "/credentials", `{"actor":7}`, http.StatusBadRequest},
		{http.MethodPost, "/credentials/not-an-id/revoke", `{"reason":"x"}`, http.StatusBadRequest},
		{http.MethodPost, "/credentials/" + id + "/revoke", "", http.StatusUnprocessableEntity},
		{http.MethodPost, "/credentials/" + id + "/revoke", "[", http.StatusBadRequest},
		{http.MethodPost, "/credentials/" + domain.OwnerActorID().String() + "/revoke", `{"reason":"x"}`, http.StatusNotFound},
	} {
		ct := map[bool]string{true: "application/json"}[c.body != ""]
		if res := a.do(c.method, "/api/v1"+c.path, ct, strings.NewReader(c.body)); res.StatusCode != c.status {
			t.Errorf("%d: %s %s: %d %s, want %d", i, c.method, c.path, res.StatusCode, res.Body, c.status)
		}
	}
	revoked := decode(t, a.do(http.MethodPost, "/api/v1/credentials/"+id+"/revoke", "application/json", strings.NewReader(`{"reason":"leaked"}`)))
	if revoked["revoked_at"] == nil || revoked["revoked_by"] != domain.OwnerActorID().String() || revoked["revoke_reason"] != "leaked" || revoked["secret"] != nil {
		t.Errorf("credential.revoke answered %v", revoked)
	}
}
