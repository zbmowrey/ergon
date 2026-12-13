package transport

import "github.com/zbmowrey/ergon/internal/core/domain"

// The set-up rows on the wire (04#2): each field of 02#3 or 02#6 by name, nil for null.

// ActorJSON is a as the fields of 02#3; it never carries a credential.
func ActorJSON(a domain.Actor) map[string]any {
	caps := make([]string, 0, len(a.Capabilities))
	for _, c := range a.Capabilities {
		caps = append(caps, string(c))
	}
	return map[string]any{
		"id": a.ID.String(), "handle": a.Handle, "display_name": a.DisplayName, "kind": string(a.Kind),
		"agent_kind": orNil(a.AgentKind), "capabilities": caps, "is_owner": a.IsOwner, "created_at": wire(a.CreatedAt),
		"disabled_at": orNil(a.DisabledAt), "last_seen_at": orNil(a.LastSeenAt),
	}
}
