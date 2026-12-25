// Package panics says what a log may say of a recovered panic.
package panics

import (
	"fmt"
	"runtime"
)

// Cause is what the log may say of a panic: the Go runtime's own message, else only the
// value's type, since a message built by the code that panicked may quote what it was working on.
func Cause(p any) error {
	if err, ok := p.(runtime.Error); ok {
		return err
	}
	return fmt.Errorf("a %T, not shown", p)
}
