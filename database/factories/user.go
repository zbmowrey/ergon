// Package factories builds model values for tests and seeders.
package factories

import (
	"go.laravel.com/factory"

	"github.com/zbmowrey/ergon/models"
)

// User builds users with a fake name, a unique email, a verified email and a password.
var User = factory.New(func(fake *factory.Faker) models.User { //nolint:gochecknoglobals // framework registry the Laravel Go scaffold reads at startup; never written after init
	return models.User{
		Name:            fake.Name(),
		Email:           fake.Unique().Email(),
		EmailVerifiedAt: new(fake.Now()),
		Password:        fake.Password(),
	}
})
