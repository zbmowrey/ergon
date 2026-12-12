// Package bridge fills the core's unit-of-work port with the framework's transactions (SP-4,
// docs/01-architecture.md section 5.1). It is shell: it may import the framework, and the core
// knows it only as ops.UnitOfWork.
package bridge

import (
	"context"

	"go.laravel.com/db"
)

// DefaultAttempts is how many times a unit runs when the database reports a deadlock or a lock
// timeout: the first run and two retries.
const DefaultAttempts = 3

// Unit runs a function in db.TransactionWithAttempts. Every query the store makes with the
// context the function receives joins the transaction through db.From(ctx) (SP-3).
//
// Inside a transaction that is already open (the test client's, or a caller's), the framework
// runs the function once as a savepoint and leaves a deadlock to the outermost transaction.
type Unit struct {
	Attempts int
}

// Do runs fn atomically, again after a deadlock, up to u.Attempts times.
func (u Unit) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	return db.TransactionWithAttempts(ctx, max(u.Attempts, 1), fn)
}
