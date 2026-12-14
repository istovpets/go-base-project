// Package logging configures logging via slog and provides common attributes for log records.
package logging

import (
	"log/slog"
	"os"
)

// Init sets as the default logger a JSON logger that writes records of level or higher to stdout.
func Init(level slog.Leveler) {
	logger := slog.New(slog.NewJSONHandler(os.Stdout,
		&slog.HandlerOptions{
			Level: level,
		}))
	slog.SetDefault(logger)
}

// Err returns an attribute with the error text, so that errors are logged the same way in all records.
func Err(err error) slog.Attr {
	return slog.String("err", err.Error())
}
