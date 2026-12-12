package feature_test

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain fails the package when a test leaves a goroutine running (03#6 T6). The framework's
// test client keeps two things for the whole binary, which are not leaks of Ergon's: the
// template-database cleaner and the connection pools it opens.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		goleak.IgnoreTopFunction("go.laravel.com/laraveltest.init.0.func1"),
		goleak.IgnoreTopFunction("database/sql.(*DB).connectionOpener"),
	)
}
