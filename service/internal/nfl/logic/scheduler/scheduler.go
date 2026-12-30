package scheduler

import (
	"context"
	"os"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/general"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/scheduler/controller"
	"github.com/rs/zerolog"
)

const (
	defaultPollInterval  = 10 * time.Second
	scheduleRetryInitial = time.Minute
	scheduleRetryMax     = time.Hour
	pollIntervalEnvVar   = "NFL_POLL_INTERVAL"
)

type (
	Scheduler struct {
		logger               zerolog.Logger
		controller           controller.Controller
		pollInterval         time.Duration
		now                  func() time.Time
		scheduleSyncInterval time.Duration
		retryInitial         time.Duration
		retryMax             time.Duration
	}
)

func New(logger zerolog.Logger, ctrl controller.Controller) *Scheduler {
	return &Scheduler{
		logger:       logger.With().Str("service", "scheduler").Logger(),
		controller:   ctrl,
		pollInterval: PollIntervalFromEnv(),
		now:          time.Now,
		retryInitial: scheduleRetryInitial,
		retryMax:     scheduleRetryMax,
	}
}

// PollIntervalFromEnv reads NFL_POLL_INTERVAL as a Go duration. Missing,
// invalid, or non-positive values fall back to the 10s default.
func PollIntervalFromEnv() time.Duration {
	return parsePollInterval(os.Getenv(pollIntervalEnvVar))
}

func parsePollInterval(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultPollInterval
	}
	interval, err := time.ParseDuration(raw)
	if err != nil || interval <= 0 {
		return defaultPollInterval
	}
	return interval
}

func (s *Scheduler) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Run starts the scheduler and blocks until ctx is canceled. It is variadic so
// existing callers using Run() continue to work; prefer RunContext in new code.
func (s *Scheduler) Run(ctxs ...context.Context) {
	ctx := context.Background()
	if len(ctxs) > 0 && ctxs[0] != nil {
		ctx = ctxs[0]
	}
	if err := s.RunContext(ctx); err != nil {
		s.logger.Error().Err(err).Msg("scheduler exited with error")
	}
}

// RunContext runs the batch poll loop and periodic schedule sync until ctx is
// canceled, returning nil after a graceful shutdown.
func (s *Scheduler) RunContext(ctx context.Context) error {
	logger := s.logger.With().Str("method", "RunContext").Logger()
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return nil
	}

	pollInterval := s.pollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}
	logger.Info().Str("poll_interval", pollInterval.String()).Msg("starting scheduler")

	var retryBackoff time.Duration
	var nextSync time.Time
	if err := s.syncSchedule(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		logger.Error().Err(err).Msg("error syncing schedule")
		retryBackoff = s.initialRetry()
		nextSync = s.currentTime().Add(retryBackoff)
	} else {
		nextSync = s.nextScheduleSyncAt(s.currentTime())
	}

	pollTicker := time.NewTicker(pollInterval)
	defer pollTicker.Stop()
	scheduleTimer := time.NewTimer(durationUntil(nextSync, s.currentTime()))
	defer scheduleTimer.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info().Msg("scheduler stopped")
			return nil
		case <-pollTicker.C:
			if err := s.controller.Poll(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				logger.Error().Err(err).Msg("error polling scoreboard")
			}
		case <-scheduleTimer.C:
			if err := s.syncSchedule(ctx); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				logger.Error().Err(err).Msg("error syncing schedule")
				if retryBackoff <= 0 {
					retryBackoff = s.initialRetry()
				} else {
					retryBackoff *= 2
					if retryBackoff > s.maxRetry() {
						retryBackoff = s.maxRetry()
					}
				}
				nextSync = s.currentTime().Add(retryBackoff)
			} else {
				retryBackoff = 0
				nextSync = s.nextScheduleSyncAt(s.currentTime())
			}
			scheduleTimer.Reset(durationUntil(nextSync, s.currentTime()))
		}
	}
}

func (s *Scheduler) syncSchedule(ctx context.Context) error {
	return s.controller.SyncScheduleContext(ctx)
}

func (s *Scheduler) initialRetry() time.Duration {
	if s.retryInitial > 0 {
		return s.retryInitial
	}
	return scheduleRetryInitial
}

func (s *Scheduler) maxRetry() time.Duration {
	if s.retryMax > 0 {
		return s.retryMax
	}
	return scheduleRetryMax
}

func (s *Scheduler) nextScheduleSyncAt(now time.Time) time.Time {
	if s.scheduleSyncInterval > 0 {
		return now.Add(s.scheduleSyncInterval)
	}
	return general.NextEasternMidnight(now)
}

func durationUntil(target, now time.Time) time.Duration {
	d := target.Sub(now)
	if d < 0 {
		return 0
	}
	return d
}
