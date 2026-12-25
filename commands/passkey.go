package commands

import (
	"context"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/zbmowrey/ergon/internal/core/domain"
	"github.com/zbmowrey/ergon/services"
)

// The owner's passkeys (02#11.1, decision ERG-2543) are added and removed on the console only, so a
// signed-in browser, or whoever drives it, cannot add a key of its own.

func onConsole(command string) domain.Caller {
	return domain.Caller{ActorID: domain.OwnerActorID(), Surface: domain.SurfaceSystem, RequestID: "console:" + command}
}

// PasskeyEnrol prints the one-time code the owner types on the page /passkeys to add a passkey.
type PasskeyEnrol struct{}

// Name is the command name used on the console.
func (*PasskeyEnrol) Name() string { return "passkey:enrol" }

// Description is the one-line help of the command.
func (*PasskeyEnrol) Description() string {
	return "Print a one-time code for adding the owner's passkey on the page /passkeys"
}

// Run makes the code and prints only it on stdout.
func (*PasskeyEnrol) Run(ctx context.Context, c *console.Console) error {
	code, err := services.From(ctx).Core.EnrolPasskey(ctx, onConsole("passkey:enrol"))
	if err != nil {
		return err
	}
	c.Infof("Open /passkeys in your own browser, signed in, and type this code within %d minutes. It works once. Afterwards run passkey:list and check that only your keys are there.", int(domain.EnrolmentTTL/time.Minute))
	c.Line(code)
	return nil
}

// PasskeyList prints the owner's passkeys and whether approvals need one.
type PasskeyList struct{}

// Name is the command name used on the console.
func (*PasskeyList) Name() string { return "passkey:list" }

// Description is the one-line help of the command.
func (*PasskeyList) Description() string {
	return "List the owner's passkeys and say whether approvals need one"
}

// Run prints one row per passkey, removed ones too.
func (*PasskeyList) Run(ctx context.Context, c *console.Console) error {
	core := services.From(ctx).Core
	keys, err := core.ListPasskeys(ctx, onConsole("passkey:list"))
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, []string{k.ID.String(), k.Name, k.CreatedAt.Format(time.DateTime), dateOr(k.LastUsedAt, "never"), dateOr(k.RemovedAt, "in use")})
	}
	c.Table([]string{"ID", "Name", "Added", "Last used", "Removed"}, rows)
	state := map[bool]string{true: "on", false: "off"}[core.PasskeyRequired()]
	c.Infof("%s is %s.", services.EnvApprovalPasskey, state)
	return nil
}

func dateOr(t *time.Time, none string) string {
	if t == nil {
		return none
	}
	return t.Format(time.DateTime)
}

// PasskeyRemove ends one passkey.
type PasskeyRemove struct{}

// Name is the command name used on the console.
func (*PasskeyRemove) Name() string { return "passkey:remove" }

// Description is the one-line help of the command.
func (*PasskeyRemove) Description() string { return "End one of the owner's passkeys, by its id" }

// Arguments names the one argument: the passkey's id as passkey:list shows it.
func (*PasskeyRemove) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "ID", Description: "The passkey's id, from passkey:list", Required: true}}
}

// Run removes the passkey.
func (*PasskeyRemove) Run(ctx context.Context, c *console.Console) error {
	if err := services.From(ctx).Core.RemovePasskey(ctx, onConsole("passkey:remove"), c.Args[0]); err != nil {
		return err
	}
	c.Successf("Passkey %s signs nothing from now on.", c.Args[0])
	return nil
}
