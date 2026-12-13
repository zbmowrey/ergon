package feature_test

import (
	"net/http"
	"testing"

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
