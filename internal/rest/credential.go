package rest

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/core/ops"
	"github.com/zbmowrey/ergon/internal/transport"
)

// credentialIssue is POST /credentials (04#3.1): 201 with the credential and its secret, which no
// other answer ever carries.
func (a *api) credentialIssue(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Actor     string              `json:"actor"`
		Name      string              `json:"name"`
		Scopes    []domain.Capability `json:"scopes"`
		ExpiresAt *time.Time          `json:"expires_at"`
		Reason    *string             `json:"reason"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	in := ops.CredentialIssueInput{Reason: body.Reason, Credential: domain.CredentialIssue{
		Actor: body.Actor, Name: body.Name, Scopes: body.Scopes, ExpiresAt: body.ExpiresAt,
	}}
	issued, err := a.core.IssueCredential(r.Context(), transport.Caller(r, domain.SurfaceAPI), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	out := transport.CredentialJSON(issued.Credential)
	if issued.Secret != "" {
		out["secret"] = issued.Secret
	}
	writeJSON(w, http.StatusCreated, out)
}

// credentialList is GET /credentials: {items}, newest first, never a secret.
func (a *api) credentialList(w http.ResponseWriter, r *http.Request) {
	creds, err := a.core.ListCredentials(r.Context(), transport.Caller(r, domain.SurfaceAPI))
	if err != nil {
		fail(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(creds))
	for _, c := range creds {
		items = append(items, transport.CredentialJSON(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{itemsKey: items})
}

// credentialRevoke is POST /credentials/{credential}/revoke with {"reason": ...}.
func (a *api) credentialRevoke(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("credential"))
	if err != nil {
		badParameter(w, r, "credential", domain.FieldMalformed, "credential must be a credential's id.")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 && !readJSON(w, r, &body) {
		return
	}
	c, err := a.core.RevokeCredential(r.Context(), transport.Caller(r, domain.SurfaceAPI), ops.CredentialRevokeInput{ID: id, Reason: body.Reason})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transport.CredentialJSON(c))
}
