package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"base-project/internal/config"
	"base-project/internal/delivery/rest"
	"base-project/internal/infrastructure/repository"
	"base-project/internal/pkg/logging"
	"base-project/internal/usecase"
)

type App struct {
	config     *config.Config
	configOnce sync.Once

	repository     repository.Repository
	repositoryOnce sync.Once

	usecase     *usecase.Usecase
	usecaseOnce sync.Once

	rest     *rest.Rest
	restOnce sync.Once
}

func New() *App {
	a := &App{}
	logging.Init(&a.Config().LogLevel)

	return a
}

// Start/Stop

func (a *App) Start(cancel context.CancelCauseFunc) error {
	if err := a.Repository().Connect(a.Config().DBConnStr, 5*time.Second); err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	a.Rest().Start(cancel)

	return nil
}

func (a *App) Stop() error {
	defer a.Repository().Close()

	return a.Rest().Stop()
}

func (a *App) CheckHealth(ctx context.Context) error {
	return a.Rest().Ping(ctx)
}

func (a *App) Wait(ctx context.Context) error {
	<-ctx.Done()

	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}

	return nil
}
