package rest

import (
	"context"
	"errors"

	"base-project/internal/domain"

	"github.com/go-fuego/fuego"
)

func errorHandler(ctx context.Context, err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return fuego.NotFoundError{Title: "Not found", Detail: err.Error(), Err: err}
	}

	return fuego.ErrorHandler(ctx, err)
}
