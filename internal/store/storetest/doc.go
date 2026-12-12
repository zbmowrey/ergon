// Package storetest is the contract suite every store must pass (TS-3). The in-memory store and
// the PostgreSQL store both run it, so the fake the core's tests use cannot drift from the real
// one (docs/03-definition-of-done.md section 5.2; docs/01-architecture.md section 11).
package storetest
