package acceptance_test

import (
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// S-02: the owner issues, rotates and revokes tokens, over REST (credentials are not on MCP:
// F-04). That only the hash is stored cannot be seen from outside; the shell's tests read the
// row (tests/feature, TestTheBootstrapCommandPrintsOneOwnerTokenOnce; P2-f).

// agent saves an agent with capabilities and issues it a token with scopes; it returns the
// credential's answer and the secret.
func agent(t *testing.T, handle string, caps, scopes []string) (map[string]any, string) {
	t.Helper()
	if status, body := api(t, http.MethodPut, "/actors/"+handle, map[string]any{
		"display_name": handle, "kind": "agent", "agent_kind": "acceptance", "capabilities": caps,
	}, ""); status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("actor.save %s: %d %v", handle, status, body)
	}
	status, cred := api(t, http.MethodPost, "/credentials", map[string]any{"actor": handle, "name": "run " + time.Now().Format(time.RFC3339Nano), "scopes": scopes}, "")
	secret, _ := cred["secret"].(string)
	if status != http.StatusCreated || !strings.HasPrefix(secret, "ergon_") {
		t.Fatalf("credential.issue for %s: %d %v", handle, status, cred)
	}
	return cred, secret
}

func TestS02_AC1_ATokenIsShownOnceAndNeverWiderThanItsActor(t *testing.T) {
	cred, secret := agent(t, "s02-ac1-worker", []string{"read", "consume"}, []string{"read"})
	status, list := api(t, http.MethodGet, "/credentials", nil, "")
	if status != http.StatusOK || strings.Contains(str(list["error"])+toJSON(t, list), secret) {
		t.Errorf("credential.list shows the secret again (%d)", status)
	}
	if code, me := apiAs(t, secret, http.MethodGet, "/actors/me", nil); code != http.StatusOK || toJSON(t, me["effective_capabilities"]) != `["read"]` {
		t.Errorf("the new token: %d %v", code, me)
	}
	status, body := api(t, http.MethodPost, "/credentials", map[string]any{"actor": "s02-ac1-worker", "name": "wide", "scopes": []string{"read", "admin"}}, "")
	if status != http.StatusUnprocessableEntity || body["code"] != "validation_failed" {
		t.Errorf("a scope the actor lacks: %d %v", status, body)
	}
	if cred["secret_hash"] != nil {
		t.Errorf("the answer carries the secret's hash: %v", cred)
	}
}

func TestS02_AC2_ARevokedTokenIsRefusedAndListedWithWhoAndWhy(t *testing.T) {
	cred, secret := agent(t, "s02-ac2-worker", []string{"read"}, []string{"read"})
	id := str(cred["id"])
	if status, body := api(t, http.MethodPost, "/credentials/"+id+"/revoke", map[string]any{"reason": "leaked in a log"}, ""); status != http.StatusOK {
		t.Fatalf("credential.revoke: %d %v", status, body)
	}
	if status, body := apiAs(t, secret, http.MethodGet, "/actors/me", nil); status != http.StatusUnauthorized || body["code"] != "unauthenticated" {
		t.Errorf("the revoked token: %d %v", status, body)
	}
	_, list := api(t, http.MethodGet, "/credentials", nil, "")
	items, _ := list["items"].([]any)
	for _, item := range items {
		if c, _ := item.(map[string]any); c["id"] == id {
			if c["revoked_at"] == nil || c["revoked_by"] == nil || c["revoke_reason"] != "leaked in a log" {
				t.Errorf("listed as %v", c)
			}
			return
		}
	}
	t.Errorf("the revoked credential is gone from the list")
}

func TestS02_AC3_RotationIssueThenRevokeNeverFailsACall(t *testing.T) {
	old, oldSecret := agent(t, "s02-ac3-worker", []string{"read"}, []string{"read"})
	_, newSecret := agent(t, "s02-ac3-worker", []string{"read"}, []string{"read"})
	for _, s := range []string{oldSecret, newSecret} {
		if _, status := mustMe(t, s); status != http.StatusOK {
			t.Fatalf("during the change: %d", status)
		}
	}
	if status, body := api(t, http.MethodPost, "/credentials/"+str(old["id"])+"/revoke", map[string]any{"reason": "rotated"}, ""); status != http.StatusOK {
		t.Fatalf("credential.revoke: %d %v", status, body)
	}
	if _, status := mustMe(t, newSecret); status != http.StatusOK {
		t.Errorf("the new token after the old one was revoked: %d", status)
	}
}

func mustMe(t *testing.T, secret string) (map[string]any, int) {
	t.Helper()
	status, me := apiAs(t, secret, http.MethodGet, "/actors/me", nil)
	return me, status
}

func TestS02_AC4_TheBootstrapCommandPrintedOneOwnerToken(t *testing.T) {
	if bin == "" {
		t.Log("the suite did not start this Ergon: its owner token came from ERGON_ACCEPTANCE_TOKEN")
		return
	}
	me, status := mustMe(t, token)
	actor, _ := me["actor"].(map[string]any)
	if status != http.StatusOK || actor["is_owner"] != true || !strings.HasPrefix(token, "ergon_") {
		t.Fatalf("the token the command printed: %d %v", status, me)
	}
	cmd := exec.Command(bin, "credential:owner-token") // #nosec G204 -- the binary this run built
	cmd.Env = runEnv
	out, err := cmd.CombinedOutput()
	if err == nil || strings.Contains(string(out), "ergon_") {
		t.Errorf("a second run while the owner holds a token: %v %q", err, out)
	}
}

func TestS02_AC5_EveryBadTokenGetsTheSameCode(t *testing.T) {
	cred, revoked := agent(t, "s02-ac5-worker", []string{"read"}, []string{"read"})
	api(t, http.MethodPost, "/credentials/"+str(cred["id"])+"/revoke", map[string]any{"reason": "probe"}, "")
	status, short := api(t, http.MethodPost, "/credentials", map[string]any{
		"actor": "s02-ac5-worker", "name": "short " + time.Now().Format(time.RFC3339Nano), "scopes": []string{"read"}, "expires_at": time.Now().Add(2 * time.Second).UTC().Format(time.RFC3339Nano),
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("a short-lived token: %d %v", status, short)
	}
	time.Sleep(2500 * time.Millisecond)
	for kind, bearer := range map[string]string{
		"missing": "", "malformed": "not-a-token", "unknown": "ergon_" + strings.Repeat("A", 43) + "_AAAAAA",
		"expired": str(short["secret"]), "revoked": revoked,
	} {
		if status, body := apiAs(t, bearer, http.MethodGet, "/actors/me", nil); status != http.StatusUnauthorized || body["code"] != "unauthenticated" {
			t.Errorf("a %s token: %d %v", kind, status, body)
		}
	}
}
