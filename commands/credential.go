package commands

import (
	"context"

	"go.laravel.com/console"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/services"
)

// OwnerToken issues the owner's first token where the database is reachable and prints its
// secret once (04#3.1 Bootstrap; S-02 criterion 4). It is refused while the owner holds a live
// credential: every other token is issued over the API (decision W2-14e).
type OwnerToken struct{}

// Name is the command name used on the console.
func (*OwnerToken) Name() string { return "credential:owner-token" }

// Description is the one-line help of the command.
func (*OwnerToken) Description() string {
	return "Issue the owner's first token and print it once (refused while the owner holds one)"
}

// Run issues the token as the owner, on the system surface, and prints only the secret on stdout.
func (*OwnerToken) Run(ctx context.Context, c *console.Console) error {
	owner := domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceSystem, RequestID: "console:credential:owner-token"}
	issued, err := services.From(ctx).Core.IssueOwnerToken(ctx, owner)
	if err != nil {
		return err
	}
	c.Info("The owner's token, shown once: keep it in your secret store. It expires " + issued.Credential.ExpiresAt.Format("2006-01-02") + ".")
	c.Line(issued.Secret)
	return nil
}
