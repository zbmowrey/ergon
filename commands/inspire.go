package commands

import (
	"context"

	"go.laravel.com/console"
	"go.laravel.com/inspiring"
)

// Inspire prints an inspiring quote.
type Inspire struct{}

// Name is the command name used on the console.
func (*Inspire) Name() string { return "inspire" }

// Description is the one-line help of the command.
func (*Inspire) Description() string { return "Display an inspiring quote" }

// Run prints one quote.
func (*Inspire) Run(_ context.Context, c *console.Console) error {
	c.Line(inspiring.Quote())

	return nil
}
