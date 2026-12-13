package transport

import "github.com/zbmowrey/ergon/internal/core/domain"

// The set-up rows on the wire (04#2): each field of 02#3 or 02#6 by name, nil for null.

// The field names the rows share.
const (
	fieldName      = "name"
	fieldCreatedAt = "created_at"
)

// LaneJSON is l as the fields of 02#6.
func LaneJSON(l domain.Lane) map[string]any {
	return map[string]any{
		"key": l.Key, fieldName: l.Name, "description": orNil(l.Description), "accepts_from": append([]string{}, l.AcceptsFrom...),
		"guarded": l.Guarded, "lease_seconds": orNil(l.LeaseSeconds), "position": l.Position, "archived_at": orNil(l.ArchivedAt),
	}
}

// TagJSON is t as the fields of 02#6, with uses, how many tasks hold it.
func TagJSON(t domain.Tag, uses int) map[string]any {
	return map[string]any{
		fieldName: t.Name, "description": orNil(t.Description), "color": orNil(t.Color), fieldCreatedAt: wire(t.CreatedAt), "uses": uses,
	}
}

// CredentialJSON is c as the fields of 04#3.1 but its secret's hash, which no answer carries.
func CredentialJSON(c domain.Credential) map[string]any {
	scopes := make([]string, 0, len(c.Scopes))
	for _, s := range c.Scopes {
		scopes = append(scopes, string(s))
	}
	return map[string]any{
		"id": c.ID.String(), "actor": c.Actor.String(), fieldName: c.Name, "scopes": scopes, "prefix": c.Prefix,
		fieldCreatedAt: wire(c.CreatedAt), "created_by": c.CreatedBy.String(), "expires_at": wire(c.ExpiresAt),
		"last_used_at": orNil(c.LastUsedAt), "revoked_at": orNil(c.RevokedAt), "revoked_by": orNil(c.RevokedBy),
		"revoke_reason": orNil(c.RevokeReason),
	}
}

// ActorJSON is a as the fields of 02#3; it never carries a credential.
func ActorJSON(a domain.Actor) map[string]any {
	caps := make([]string, 0, len(a.Capabilities))
	for _, c := range a.Capabilities {
		caps = append(caps, string(c))
	}
	return map[string]any{
		"id": a.ID.String(), "handle": a.Handle, "display_name": a.DisplayName, "kind": string(a.Kind),
		"agent_kind": orNil(a.AgentKind), "capabilities": caps, "is_owner": a.IsOwner, fieldCreatedAt: wire(a.CreatedAt),
		"disabled_at": orNil(a.DisabledAt), "last_seen_at": orNil(a.LastSeenAt),
	}
}
