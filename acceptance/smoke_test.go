package acceptance_test

import (
	"net/http"
	"testing"
)

// P2-h: for one release the environment's token is accepted beside credentials, as the smoke
// actor, which reads and never writes.
func TestTheEnvironmentTokenSpeaksAsTheReadOnlySmokeActor(t *testing.T) {
	if envToken == "" {
		t.Log("the suite did not start this Ergon, so it has no environment token to check")
		return
	}
	status, me := apiAs(t, envToken, http.MethodGet, "/actors/me", nil)
	if actor, _ := me["actor"].(map[string]any); status != http.StatusOK || actor["handle"] != "smoke" || me["credential"] != nil {
		t.Fatalf("actor.me with the environment's token: %d %v", status, me)
	}
	if status, body := apiAs(t, envToken, http.MethodPost, "/tasks", map[string]any{"title": "from the smoke"}); status != http.StatusForbidden || body["code"] != "forbidden" {
		t.Errorf("task.create with the environment's token: %d %v", status, body)
	}
}
