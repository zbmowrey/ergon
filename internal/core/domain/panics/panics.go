// Package panics says what a log may say of a recovered panic.
package panics

import (
	"fmt"
	"runtime"
	"strings"
)

// Cause is what the log may say of a panic: the Go runtime's own message, else only the
// value's type, since a message built by the code that panicked may quote what it was working on.
func Cause(p any) error {
	if err, ok := p.(runtime.Error); ok {
		return err
	}
	return fmt.Errorf("a %T, not shown", p)
}

// Stack is the panicking goroutine's calls, a function and its line each, for the deferred
// function that recovered to call. debug.Stack would add the words each call was passed, and a
// number among them would show there.
func Stack() string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)]) // from the panic on: not Callers, Stack or the deferred function
	var b strings.Builder
	for {
		f, more := frames.Next()
		fmt.Fprintf(&b, "%s\n\t%s:%d\n", f.Function, f.File, f.Line)
		if !more {
			return b.String()
		}
	}
}
