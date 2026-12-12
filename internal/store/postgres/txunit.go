package postgres

import (
	"context"
	"database/sql"
	"errors"
)

// TxUnit is the unit of work over a plain *sql.DB with no framework: the store's own tests
// and the concurrency suite use it (01#6, ports table). Production uses the shell's bridge.
// It does not retry; deadlock retry is the bridge's (B5).
type TxUnit struct {
	DB *sql.DB
}

type txKey struct{}

// Do runs fn in one transaction. A unit inside a unit joins the outer one.
func (u TxUnit) Do(ctx context.Context, fn func(ctx context.Context) error) (err error) {
	if _, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return fn(ctx)
	}
	tx, err := u.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return errors.Join(err, ignoreDone(tx.Rollback()))
	}
	return tx.Commit()
}

// Handle is the Handle for stores used with this unit: the context's transaction, or the pool.
func (u TxUnit) Handle(ctx context.Context) DBTX {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx
	}
	return u.DB
}

func ignoreDone(err error) error {
	if errors.Is(err, sql.ErrTxDone) {
		return nil
	}
	return err
}
