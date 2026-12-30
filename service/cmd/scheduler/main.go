package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/rmarken5/mini-score/service/cmd/internal"
	mlbfetcher "github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	mlbrepository "github.com/rmarken5/mini-score/service/internal/mlb/repository"
	mlbscheduler "github.com/rmarken5/mini-score/service/internal/mlb/scheduler"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/migrations"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/scheduler"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/scheduler/controller"
	"github.com/rs/zerolog"
)

const upstreamHTTPTimeout = 15 * time.Second

func main() {
	logger := createLogger()

	db := internal.MustConnectDatabase(logger)
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error().Err(err).Msg("closing database connection")
		}
	}()

	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), 30*time.Second)
	if err := migrations.Run(migrateCtx, db); err != nil {
		cancelMigrate()
		logger.Fatal().Err(err).Msg("failed to apply database migrations")
	}
	cancelMigrate()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	nflScheduler := createScheduler(logger, db)
	mlbScheduler := createMLBScheduler(logger, db)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		nflScheduler.Run(ctx)
	}()
	go func() {
		defer wg.Done()
		mlbScheduler.Run(ctx)
	}()
	wg.Wait()

	logger.Info().Msg("scheduler exited")
}

func createLogger() zerolog.Logger {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()
	logger = logger.With().Str("service", "scheduleRunner").Logger()
	return logger
}

func createScheduler(logger zerolog.Logger, db *sqlx.DB) *scheduler.Scheduler {

	ctrl := controller.NewLogic(logger, db)
	sch := scheduler.New(logger, ctrl)
	return sch
}

func createMLBScheduler(logger zerolog.Logger, db *sqlx.DB) *mlbscheduler.Scheduler {
	httpClient := &http.Client{Timeout: upstreamHTTPTimeout}
	fetch := mlbfetcher.NewFetcher(httpClient)
	repo := mlbrepository.New(db)
	return mlbscheduler.New(logger, fetch, repo)
}
