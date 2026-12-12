// Package postgres is the PostgreSQL store: schema and query SQL and the code generated from it.
//
// It never opens a connection or a transaction of its own in production. It asks a Handle for
// the handle of the context it is given (SP-3), which is the shell's transaction when one is
// open, so its queries join the unit of work (SP-4) and the test client's rollback.
package postgres
