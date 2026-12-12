package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule registers the scheduled commands: the inspire quote, hourly.
func Schedule(_ context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
}
