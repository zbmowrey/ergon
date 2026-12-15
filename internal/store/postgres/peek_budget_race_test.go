//go:build race

package postgres_test

import "time"

// peekBudget is C-17 criterion 3's 200 ms, five times over under the race detector.
const peekBudget = time.Second
