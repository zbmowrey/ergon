// Package memory is the in-memory store the core's tests use. It passes the same contract
// suite as the PostgreSQL store (internal/store/storetest), rollback included, so a test over
// it cannot pass on behaviour the real store lacks.
package memory
