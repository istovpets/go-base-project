package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"base-project/internal/app"
	"base-project/internal/pkg/logging"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

// run starts the application and waits for it to stop. An error means abnormal
// termination: main then exits with a non-zero code.
func run() (err error) {
	defer app.Recover(&err)

	a := app.New()

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Debug("application starting...")

	err = a.Start(cancel)
	if err != nil {
		slog.Error("failed to start the application", logging.Err(err))

		return err
	}

	defer func() {
		stopErr := a.Stop()
		if stopErr != nil {
			slog.Error("error occurred while stopping the application", logging.Err(stopErr))

			if err == nil {
				err = stopErr
			}
		}

		slog.Debug("application stopped")
	}()

	err = a.CheckHealth(ctx)
	if err != nil {
		slog.Error("failed to check health", logging.Err(err))
		cancel(err)

		return err
	}

	slog.Debug("application started")

	err = a.Wait(ctx)
	if err != nil {
		slog.Error("shutdown due to error", logging.Err(err))
	}

	slog.Debug("application stopping...")

	return err
}
