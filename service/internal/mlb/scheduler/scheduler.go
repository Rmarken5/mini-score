// Package scheduler polls the MLB StatsAPI hydrated schedule and writes
// changed games and inning scores to the database. The HTTP service reads the
// stored scoreboard, mirroring the NFL worker/read-path separation.
package scheduler

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rs/zerolog"
)

const (
	defaultPollInterval = 10 * time.Second
	pollIntervalEnvVar  = "MLB_POLL_INTERVAL"

	// The poll window includes yesterday (to finalize late West Coast games),
	// today, and tomorrow (so the next day's schedule is already available).
	pollWindowBeforeDays = 1
	pollWindowAfterDays  = 1
)

var easternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

type (
	ScoreboardFetcher interface {
		FetchScoreRange(ctx context.Context, start, end time.Time) ([]fetcher.FetchScoreResponse, error)
	}

	GameWriter interface {
		UpsertGames(ctx context.Context, games []repository.Game, innings []repository.InningScore) error
	}

	Scheduler struct {
		logger           zerolog.Logger
		fetcher          ScoreboardFetcher
		repo             GameWriter
		pollInterval     time.Duration
		now              func() time.Time
		lastFingerprints map[string]string
	}
)

func New(logger zerolog.Logger, scoreboard ScoreboardFetcher, repo GameWriter) *Scheduler {
	return &Scheduler{
		logger:           logger.With().Str("service", "mlbScheduler").Logger(),
		fetcher:          scoreboard,
		repo:             repo,
		pollInterval:     PollIntervalFromEnv(),
		now:              time.Now,
		lastFingerprints: make(map[string]string),
	}
}

// PollIntervalFromEnv reads MLB_POLL_INTERVAL as a Go duration. Missing,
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

// Run polls immediately and then on the configured interval until ctx is
// canceled.
func (s *Scheduler) Run(ctx context.Context) {
	logger := s.logger.With().Str("method", "Run").Logger()
	if ctx == nil {
		ctx = context.Background()
	}

	interval := s.pollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	logger.Info().Str("poll_interval", interval.String()).Msg("starting MLB scheduler")

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if err := s.Poll(ctx); err != nil && ctx.Err() == nil {
			logger.Error().Err(err).Msg("error polling MLB scoreboard")
		}
		select {
		case <-ctx.Done():
			logger.Info().Msg("MLB scheduler stopped")
			return
		case <-ticker.C:
		}
	}
}

// Poll fetches the hydrated schedule for the current Eastern window and
// writes only games whose stored representation changed.
func (s *Scheduler) Poll(ctx context.Context) error {
	logger := s.logger.With().Str("method", "Poll").Logger()
	now := s.currentTime()
	local := now.In(easternLocation)
	startDate := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, easternLocation).AddDate(0, 0, -pollWindowBeforeDays)
	endDate := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, easternLocation).AddDate(0, 0, pollWindowAfterDays)

	responses, err := s.fetcher.FetchScoreRange(ctx, startDate, endDate)
	if err != nil {
		return fmt.Errorf("fetching MLB scoreboard: %w", err)
	}

	nextFingerprints := make(map[string]string, len(responses))
	changedGames := make([]repository.Game, 0)
	changedInnings := make([]repository.InningScore, 0)

	for _, response := range responses {
		game, innings, ok := mapGame(response)
		if !ok {
			logger.Debug().Int("game_pk", response.GamePk).Msg("skipping incomplete MLB game")
			continue
		}
		fingerprint := gameFingerprint(game, innings)
		nextFingerprints[game.ID] = fingerprint
		if s.lastFingerprints[game.ID] == fingerprint {
			continue
		}
		changedGames = append(changedGames, game)
		changedInnings = append(changedInnings, innings...)
	}

	if len(changedGames) > 0 {
		if err := s.repo.UpsertGames(ctx, changedGames, changedInnings); err != nil {
			return fmt.Errorf("persisting MLB games: %w", err)
		}
	}
	s.lastFingerprints = nextFingerprints
	logger.Debug().
		Int("games", len(responses)).
		Int("changed", len(changedGames)).
		Time("window_start", startDate).
		Time("window_end", endDate).
		Msg("polled MLB scoreboard")
	return nil
}

func mapGame(response fetcher.FetchScoreResponse) (repository.Game, []repository.InningScore, bool) {
	if response.GamePk <= 0 {
		return repository.Game{}, nil, false
	}
	away := strings.TrimSpace(response.GameData.Teams.Away.Abbreviation)
	home := strings.TrimSpace(response.GameData.Teams.Home.Abbreviation)
	if away == "" || home == "" {
		return repository.Game{}, nil, false
	}
	if response.GameData.DateTime.DateTime.IsZero() {
		return repository.Game{}, nil, false
	}

	id := strconv.Itoa(response.GamePk)
	game := repository.Game{
		ID:                   id,
		GameTime:             response.GameData.DateTime.DateTime.UTC(),
		StatusCode:           response.GameData.Status.StatusCode,
		DetailedState:        response.GameData.Status.DetailedState,
		AwayTeam:             away,
		HomeTeam:             home,
		AwayScore:            response.LiveData.Linescore.Teams.Away.Runs,
		HomeScore:            response.LiveData.Linescore.Teams.Home.Runs,
		AwayHits:             response.LiveData.Linescore.Teams.Away.Hits,
		HomeHits:             response.LiveData.Linescore.Teams.Home.Hits,
		AwayErrors:           response.LiveData.Linescore.Teams.Away.Errors,
		HomeErrors:           response.LiveData.Linescore.Teams.Home.Errors,
		CurrentInning:        response.LiveData.Linescore.CurrentInning,
		CurrentInningOrdinal: response.LiveData.Linescore.CurrentInningOrdinal,
		InningHalf:           response.LiveData.Linescore.InningHalf,
	}

	innings := make([]repository.InningScore, 0, len(response.LiveData.Linescore.Innings)*2)
	for index, inning := range response.LiveData.Linescore.Innings {
		number := inning.Num
		if number <= 0 {
			number = index + 1
		}
		innings = append(innings,
			repository.InningScore{GameID: id, Half: "away", Inning: number, Runs: inning.Away.Runs},
			repository.InningScore{GameID: id, Half: "home", Inning: number, Runs: inning.Home.Runs},
		)
	}
	return game, innings, true
}

func gameFingerprint(game repository.Game, innings []repository.InningScore) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s|%d|%s|%s|%s|%s|%d|%d|%d|%d|%d|%d|%d|%s|%s",
		game.ID, game.GameTime.UTC().Unix(), game.StatusCode, game.DetailedState, game.AwayTeam, game.HomeTeam,
		game.AwayScore, game.HomeScore, game.AwayHits, game.HomeHits, game.AwayErrors, game.HomeErrors,
		game.CurrentInning, game.CurrentInningOrdinal, game.InningHalf,
	)
	for _, inning := range innings {
		fmt.Fprintf(&sb, "|%s:%d:%d", inning.Half, inning.Inning, inning.Runs)
	}
	return sb.String()
}
