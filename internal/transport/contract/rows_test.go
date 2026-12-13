package contract_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/internal/transport"
	"github.com/zbmowrey/ergon/internal/transport/contract"
)

// TestTransportRowsMatchTheirSchemas: each wire row transport writes, as REST sends it (nulls)
// and as MCP sends it (nulls left out), is valid against its schema and has no member the schema
// does not name, with every nullable member null and then set.
func TestTransportRowsMatchTheirSchemas(t *testing.T) {
	t.Parallel()
	at := time.Unix(1_800_000_000, 0)
	agent, words, key, seq := "claude", "why", "k-1", int64(3)
	status, id := domain.StatusInbox, uuid.New()
	rows := []struct {
		name         string
		schema       *contract.Schema
		bare, filled map[string]any
	}{
		{
			"actor", contract.Actor(),
			transport.ActorJSON(domain.Actor{ID: id, Handle: "a", Kind: "agent", CreatedAt: at}),
			transport.ActorJSON(domain.Actor{ID: id, Handle: "a", Kind: "agent", AgentKind: &agent, Capabilities: []domain.Capability{domain.CapRead}, CreatedAt: at, DisabledAt: &at, LastSeenAt: &at}),
		},
		{
			"lane", contract.Lane(),
			transport.LaneJSON(domain.Lane{Key: "any", Name: "Any"}),
			transport.LaneJSON(domain.Lane{Key: "any", Name: "Any", Description: &words, AcceptsFrom: []string{"x"}, LeaseSeconds: &seq, ArchivedAt: &at}),
		},
		{
			"tag", contract.Tag(),
			transport.TagJSON(domain.Tag{Name: "ops", CreatedAt: at}, 0),
			transport.TagJSON(domain.Tag{Name: "ops", Description: &words, Color: &words, CreatedAt: at}, 2),
		},
		{
			"credential", contract.Credential(),
			transport.CredentialJSON(domain.Credential{ID: id, Actor: id, CreatedBy: id, CreatedAt: at, ExpiresAt: at}),
			transport.CredentialJSON(domain.Credential{ID: id, Actor: id, CreatedBy: id, CreatedAt: at, ExpiresAt: at, LastUsedAt: &at, RevokedAt: &at, RevokedBy: &id, RevokeReason: &words}),
		},
		{
			"me", contract.Me(),
			transport.MeJSON(domain.Actor{ID: id, Kind: "human", CreatedAt: at}, nil, nil),
			transport.MeJSON(domain.Actor{ID: id, Kind: "human", CreatedAt: at}, &domain.Credential{ID: id, ExpiresAt: at}, []domain.Capability{domain.CapAdmin}),
		},
		{
			"event", contract.Event(),
			transport.EventJSON(domain.Event{ID: id, Actor: id, EntityID: id, OccurredAt: at, Surface: domain.SurfaceAPI, Entity: domain.EntityTask, Action: "task.create"}),
			transport.EventJSON(domain.Event{
				ID: id, Actor: id, EntityID: id, OccurredAt: at, Surface: domain.SurfaceMCP, Entity: domain.EntityTask, Action: "task.create",
				OnBehalfOf: &id, SessionRef: &words, WorkerLabel: &words, TaskID: &id, AttemptID: &id, Reason: &words,
				FromStatus: &status, ToStatus: &status, TaskVersion: &seq, RequestID: &key, IdempotencyKey: &key,
				Changes: []domain.Change{{Field: "title", Before: json.RawMessage("null"), After: json.RawMessage(`"x"`)}},
			}),
		},
	}
	for _, row := range rows {
		rs := resolved(t, row.schema)
		for _, m := range []map[string]any{row.bare, row.filled, transport.Compact(row.bare), transport.Compact(row.filled)} {
			doc := asJSON(t, m)
			if err := rs.Validate(doc); err != nil {
				t.Errorf("%s: %v", row.name, err)
			}
			members, _ := doc.(map[string]any)
			for name := range members {
				if _, ok := row.schema.Properties[name]; !ok {
					t.Errorf("%s: member %q is sent and not in the schema", row.name, name)
				}
			}
		}
	}
}
