package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zbmowrey/ergon/tests"

	"go.laravel.com/db"

	"github.com/zbmowrey/ergon/commands"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/services"
)

// TestACredentialSpeaksThroughTheShellUntilRevoked: the shell's REST handler takes a credential
// issued in its own database (PostgreSQL), and refuses it once revoked (S-02 criterion 2).
func TestACredentialSpeaksThroughTheShellUntilRevoked(t *testing.T) {
	ctx := surfaces(t).Context()
	s := services.From(ctx)
	issued, err := s.Core.IssueCredential(ctx, ownerCaller, ops.CredentialIssueInput{Credential: domain.CredentialIssue{
		Actor: domain.OwnerHandle, Name: "script", Scopes: domain.AllCapabilities(),
	}})
	if err != nil {
		t.Fatal(err)
	}
	me := call{http.MethodGet, "/actors/me", ""}
	if code := send(ctx, s.REST, issued.Secret, me); code != http.StatusOK {
		t.Fatalf("with the new credential: %d", code)
	}
	if _, err := s.Core.RevokeCredential(ctx, ownerCaller, ops.CredentialRevokeInput{ID: issued.Credential.ID, Reason: "done"}); err != nil {
		t.Fatal(err)
	}
	if code := send(ctx, s.REST, issued.Secret, me); code != http.StatusUnauthorized {
		t.Errorf("with the revoked credential: %d", code)
	}
}

// TestTheBootstrapCommandPrintsOneOwnerTokenOnce: on an instance whose owner holds no token, the
// command prints one owner token, stored as its hash only; run again, it refuses (W2-14e).
func TestTheBootstrapCommandPrintsOneOwnerTokenOnce(t *testing.T) {
	if (&commands.OwnerToken{}).Description() == "" {
		t.Error("the command has no description for its help")
	}
	client := surfaces(t)
	first := client.Command("credential:owner-token").AssertSuccessful()
	secret := strings.TrimSpace(first.Stdout)
	if !domain.SecretWellFormed(secret) || strings.Count(first.Stdout+first.Stderr, "ergon_") != 1 {
		t.Fatalf("stdout %q, stderr %q: want the secret alone on stdout, once", first.Stdout, first.Stderr)
	}
	client.AssertDatabaseHas("credentials", db.Values{"secret_hash": domain.SecretHash(secret), "actor": domain.OwnerActorID()})
	client.AssertDatabaseMissing("credentials", db.Values{"secret_hash": secret})
	again := client.Command("credential:owner-token").AssertFailed()
	if strings.Contains(again.Stdout+again.Stderr, "ergon_") {
		t.Errorf("a second run printed a token: %q %q", again.Stdout, again.Stderr)
	}
	me := tests.Decode(t, client.WithHeader("Authorization", "Bearer "+secret).GetJSON("/api/v1/actors/me").AssertOK())
	if actor, _ := me["actor"].(map[string]any); actor["is_owner"] != true {
		t.Errorf("the bootstrap token speaks as %v", me["actor"])
	}
}
