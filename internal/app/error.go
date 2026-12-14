package app

import (
	"log/slog"

	"base-project/internal/pkg/logging"
)

type PanicError struct {
	Err error
}

func (e *PanicError) Error() string {
	return e.Err.Error()
}

func panicError(err error) {
	panic(&PanicError{Err: err})
}

// Recover recovers a PanicError panic and stores its error in *errp, so that main
// exits with a non-zero code. It is a function rather than a method: it is deferred before
// calling New, which may panic itself. Other panics are re-raised.
func Recover(errp *error) {
	if r := recover(); r != nil {
		if err, ok := r.(*PanicError); ok {
			slog.Error("failed to initialize application", logging.Err(err))
			*errp = err.Err

			return
		}

		panic(r)
	}
}
