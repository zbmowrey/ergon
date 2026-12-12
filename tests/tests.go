// Package tests starts the application for the shell's feature tests.
package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/zbmowrey/ergon/bootstrap"
)

// memoryDriver is the in-memory driver every store of the test application uses.
const memoryDriver = "memory"

// New starts the application on the test settings (in-memory stores, sync queue, log mailer, a
// refreshed database) and returns a client for it; with options may override them.
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          memoryDriver,
			"FEATURE_STORE":        memoryDriver,
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       memoryDriver,
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       memoryDriver,
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, bootstrap.Options(), with...)
}
