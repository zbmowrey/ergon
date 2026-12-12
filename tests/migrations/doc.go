// Package migrations holds TS-11 (docs/03-definition-of-done.md section 5): Ergon's migrations run
// through migrate, the binary's own command, on real PostgreSQL. The tests build the binary and
// drive it, and read the store's SQL files from the tree; they import nothing from this module.
package migrations
