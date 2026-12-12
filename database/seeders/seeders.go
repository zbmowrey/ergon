package seeders

import (
	"context"

	laravel "go.laravel.com"

	"github.com/zbmowrey/ergon/database/factories"
	"github.com/zbmowrey/ergon/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database, WithoutEvents: true},
}

func database(ctx context.Context) error {
	// _, err := factories.User.CreateMany(ctx, 10)

	_, err := factories.User.Create(ctx, func(user *models.User) {
		user.Name = "Test User"
		user.Email = "test@example.com"
	})

	return err
}
