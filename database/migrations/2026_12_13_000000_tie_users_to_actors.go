package migrations

import (
	"context"

	"go.laravel.com/schema"

	"github.com/zbmowrey/ergon/internal/core/domain"
)

// tieUsersToActors gives every login user the actor it signs in as (SP-10). v1 has one human, so
// a login user is the owner's (A-5, D-10): the column defaults to the owner actor, which also ties
// a login made before this migration to the owner. The key keeps a user from naming an actor that
// does not exist. Its name sorts after the store's files, so the actors table is there.
func tieUsersToActors(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.UUID("actor_id").Default(domain.OwnerActorID().String())
		table.Foreign("actor_id").References("actors", "id")
	})
}
