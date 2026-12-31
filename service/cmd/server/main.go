package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	_ "github.com/lib/pq"
	"github.com/rmarken5/mini-score/service/cmd/internal"
	mlbfacade "github.com/rmarken5/mini-score/service/internal/mlb/facade"
	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/migrations"
	nflfacade "github.com/rmarken5/mini-score/service/internal/nfl/logic/rest"
	"github.com/rmarken5/mini-score/service/internal/rest/http/handlers"
	agent "github.com/rmarken5/mini-score/service/internal/rest/user-agent"
	"github.com/rs/zerolog"
)

const (
	defaultListenAddr = ":8080"

	readHeaderTimeout      = 10 * time.Second
	readTimeout            = 15 * time.Second
	writeTimeout           = 30 * time.Second
	idleTimeout            = 60 * time.Second
	shutdownTimeout        = 10 * time.Second
	readinessTimeout       = 2 * time.Second
	mlbFallbackHTTPTimeout = 10 * time.Second
)

func init() {
	timezone := "America/New_York"
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		panic(err)
	}
	// Set the default timezone
	time.Local = loc
}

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
	mlbFallback := fetcher.NewFetcher(&http.Client{Timeout: mlbFallbackHTTPTimeout})
	mlbFacade := mlbfacade.NewScoreFacade(logger, db, mlbFallback)
	nflFacade := nflfacade.NewScoreboardFacade(logger, db)

	e := newRouter(logger, db, mlbFacade, nflFacade)

	httpServer := &http.Server{
		Addr:              listenAddr(),
		Handler:           e,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- httpServer.ListenAndServe()
	}()
	logger.Info().Str("addr", httpServer.Addr).Msg("starting http server")

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal().Err(err).Msg("http server failed")
		}
	case <-ctx.Done():
		logger.Info().Msg("shutdown signal received; stopping http server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Error().Err(err).Msg("graceful shutdown failed; closing http server")
			if closeErr := httpServer.Close(); closeErr != nil {
				logger.Error().Err(closeErr).Msg("error closing http server")
			}
		}
		if err := <-serverErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error().Err(err).Msg("http server exited with error")
		}
		logger.Info().Msg("http server stopped")
	}
}

func listenAddr() string {
	if addr := strings.TrimSpace(os.Getenv("ADDR")); addr != "" {
		return addr
	}
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		if strings.HasPrefix(port, ":") {
			return port
		}
		return ":" + port
	}
	return defaultListenAddr
}

func newRouter(logger zerolog.Logger, db *sqlx.DB, mlbFacade mlbfacade.ScoreFacade, nflFacade nflfacade.ScoreboardFacade) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = newHTTPErrorHandler(logger)
	e.Use(middleware.RequestID())
	e.Use(requestLogger(logger))
	e.Use(middleware.Recover())
	e.Use(agent.HandleUserAgent)
	e.Use(middleware.GzipWithConfig(middleware.GzipConfig{
		Level:     5,
		MinLength: 256,
	}))

	s := handlers.NewServer(mlbFacade, nflFacade)
	idxHandler := handlers.NewIndexHandler(log.New(os.Stdout, "", log.LstdFlags))
	e.GET("/", idxHandler.ServeHTTP)
	privacyHandler := handlers.NewPrivacyHandler(log.New(os.Stdout, "", log.LstdFlags))
	e.GET("/privacy", privacyHandler.ServeHTTP)
	e.GET("/health", healthHandler)
	e.GET("/readyz", readyHandler(logger, db))
	e.GET("/mlb/:date", s.PrintBaseballGames)
	e.GET("/mlb", s.PrintBaseballGames)
	e.GET("/nfl/:date", s.PrintFootballGames)
	e.GET("/nfl", s.PrintFootballGames)

	v1 := e.Group("/v1", middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:  []string{"*"},
		AllowMethods:  []string{http.MethodGet, http.MethodHead, http.MethodOptions},
		AllowHeaders:  []string{"If-None-Match", echo.HeaderContentType},
		ExposeHeaders: []string{"ETag"},
		MaxAge:        86400,
	}))
	v1.GET("/mlb/:date", s.BaseballScoreboardJSON)
	v1.GET("/mlb", s.BaseballScoreboardJSON)
	v1.GET("/nfl/:date", s.FootballScoreboardJSON)
	v1.GET("/nfl", s.FootballScoreboardJSON)

	return e
}

func healthHandler(c echo.Context) error {
	return c.String(http.StatusOK, "ok")
}

func readyHandler(logger zerolog.Logger, db *sqlx.DB) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx, cancel := context.WithTimeout(c.Request().Context(), readinessTimeout)
		defer cancel()

		if db == nil {
			logger.Error().Msg("readiness check failed: database is not configured")
			return c.String(http.StatusServiceUnavailable, "not ready")
		}
		if err := db.PingContext(ctx); err != nil {
			logger.Error().Err(err).Msg("readiness check failed: database ping failed")
			return c.String(http.StatusServiceUnavailable, "not ready")
		}
		return c.String(http.StatusOK, "ok")
	}
}

func requestLogger(logger zerolog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			err := next(c)

			status := c.Response().Status
			if err != nil {
				var he *echo.HTTPError
				if errors.As(err, &he) {
					status = he.Code
				} else {
					status = http.StatusInternalServerError
				}
			}

			path := c.Request().URL.Path
			if (path == "/health" || path == "/readyz") && err == nil && status >= http.StatusOK && status < http.StatusMultipleChoices {
				return nil
			}

			var event *zerolog.Event
			switch {
			case status >= http.StatusInternalServerError:
				event = logger.Error()
			case status >= http.StatusBadRequest:
				event = logger.Warn()
			default:
				event = logger.Info()
			}
			if err != nil {
				event = event.Err(err)
			}
			event.
				Str("request_id", c.Response().Header().Get(echo.HeaderXRequestID)).
				Str("method", c.Request().Method).
				Str("path", path).
				Int("status", status).
				Dur("latency", time.Since(start)).
				Str("remote_ip", c.RealIP()).
				Msg("http request")

			return err
		}
	}
}

func newHTTPErrorHandler(logger zerolog.Logger) echo.HTTPErrorHandler {
	return func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}

		code := http.StatusInternalServerError
		message := http.StatusText(http.StatusInternalServerError)

		var he *echo.HTTPError
		if errors.As(err, &he) {
			code = he.Code
			if code >= http.StatusInternalServerError {
				// Never leak internal error details to clients; log them instead.
				logged := he.Internal
				if logged == nil {
					logged = err
				}
				logger.Error().
					Err(logged).
					Int("status", code).
					Str("method", c.Request().Method).
					Str("path", c.Request().URL.Path).
					Msg("request failed")
			} else {
				if he.Message != nil {
					message = fmt.Sprint(he.Message)
				} else {
					message = http.StatusText(code)
				}
				if he.Internal != nil {
					logger.Error().
						Err(he.Internal).
						Int("status", code).
						Str("method", c.Request().Method).
						Str("path", c.Request().URL.Path).
						Msg("request failed")
				}
			}
		} else {
			logger.Error().
				Err(err).
				Int("status", code).
				Str("method", c.Request().Method).
				Str("path", c.Request().URL.Path).
				Msg("unhandled request error")
		}

		var writeErr error
		if c.Request().Method == http.MethodHead {
			writeErr = c.NoContent(code)
		} else {
			writeErr = c.JSON(code, map[string]string{"message": message})
		}
		if writeErr != nil {
			logger.Error().Err(writeErr).Msg("failed to write error response")
		}
	}
}

func createLogger() zerolog.Logger {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	logger := zerolog.New(os.Stdout).With().Timestamp().Logger()
	logger = logger.With().Str("service", "rest").Logger()
	return logger
}
