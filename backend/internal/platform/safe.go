package platform

import (
	"fmt"
	"log/slog"
	"runtime/debug"
)

// PanicError is a panic turned into an error by Safely.
type PanicError struct {
	Value any
	Stack []byte
}

func (e *PanicError) Error() string { return fmt.Sprintf("unexpected failure: %v", e.Value) }

// Safely runs fn and turns a panic into a *PanicError. Goroutines that parse
// outside data (catalogue answers, photos) use it, because a panic in a
// goroutine of its own would stop the whole server.
func Safely(fn func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = &PanicError{Value: p, Stack: debug.Stack()}
		}
	}()
	return fn()
}

// BestEffort logs a failed step that must not fail the request it belongs
// to (cache writes, counters, clean-ups). It is never used where a failure
// changes security or data: those return the error.
func BestEffort(step string, err error) {
	if err != nil {
		slog.Warn("best-effort step failed", "step", step, "err", err.Error())
	}
}
