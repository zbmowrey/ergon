// Package listeners holds the application's event listeners.
package listeners

import (
	"context"
	"log/slog"

	"github.com/zbmowrey/ergon/events"
)

// HandleExample logs that an ExampleEvent arrived.
func HandleExample(ctx context.Context, e events.ExampleEvent) error {
	slog.InfoContext(ctx, "Example event received", "id", e.ID)

	return nil
}
