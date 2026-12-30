package facade

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/mapping"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rmarken5/mini-score/service/internal/mlb/writer"
	"github.com/rmarken5/mini-score/service/internal/rest/user-agent"
	"github.com/rs/zerolog"
)

const (
	defaultFallbackCacheTTL      = 30 * time.Second
	defaultFallbackCacheMaxItems = 64
	fallbackCacheTTLEnvVar       = "MLB_FALLBACK_CACHE_TTL"
)

var easternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

type (
	ScoreFacade interface {
		ProcessScores(ctx context.Context, date time.Time) (string, error)
	}

	// CompactScoreFacade is implemented by ScoreFacadeImpl and exposes the
	// compact single-line-per-game renderer alongside the pretty output.
	CompactScoreFacade interface {
		ScoreFacade
		ProcessScoresCompact(ctx context.Context, date time.Time) (string, error)
	}

	// GameReader is the database read surface needed to render an MLB
	// scoreboard. It is satisfied by *repository.Repository.
	GameReader interface {
		ListGames(ctx context.Context, start, end time.Time) ([]repository.Game, error)
		ListInnings(ctx context.Context, start, end time.Time) ([]repository.InningScore, error)
	}

	// GameWriter persists fallback results fetched from the MLB API.
	GameWriter interface {
		UpsertGames(ctx context.Context, games []repository.Game, innings []repository.InningScore) error
	}

	// DateFetcher is the backup upstream used when a requested date has no
	// rows in the database. It is satisfied by *fetcher.Fetcher.
	DateFetcher interface {
		FetchScoreDays(ctx context.Context, date time.Time) ([]fetcher.FetchScoreResponse, error)
	}

	ScoreFacadeImpl struct {
		logger   zerolog.Logger
		reader   GameReader
		writer   GameWriter
		fallback DateFetcher
		cache    *fallbackCache
	}
)

// NewScoreFacade builds the database-backed MLB scoreboard facade. The
// database is always read first; when a date has no stored games and upstream
// is non-nil, the single date is fetched from the MLB API as a fallback and
// persisted for subsequent requests.
func NewScoreFacade(logger zerolog.Logger, db *sqlx.DB, upstream DateFetcher) *ScoreFacadeImpl {
	repo := repository.New(db)
	return &ScoreFacadeImpl{
		logger:   logger.With().Str("service", "mlbFacade").Logger(),
		reader:   repo,
		writer:   repo,
		fallback: upstream,
		cache:    newFallbackCache(fallbackTTLFromEnv(), defaultFallbackCacheMaxItems),
	}
}

func newScoreFacadeWithReader(logger zerolog.Logger, reader GameReader) *ScoreFacadeImpl {
	return &ScoreFacadeImpl{
		logger: logger.With().Str("service", "mlbFacade").Logger(),
		reader: reader,
	}
}

func newScoreFacadeWithFallback(logger zerolog.Logger, reader GameReader, writer GameWriter, upstream DateFetcher) *ScoreFacadeImpl {
	return &ScoreFacadeImpl{
		logger:   logger.With().Str("service", "mlbFacade").Logger(),
		reader:   reader,
		writer:   writer,
		fallback: upstream,
		cache:    newFallbackCache(defaultFallbackCacheTTL, defaultFallbackCacheMaxItems),
	}
}

func fallbackTTLFromEnv() time.Duration {
	raw := strings.TrimSpace(os.Getenv(fallbackCacheTTLEnvVar))
	if raw == "" {
		return defaultFallbackCacheTTL
	}
	ttl, err := time.ParseDuration(raw)
	if err != nil || ttl <= 0 {
		return defaultFallbackCacheTTL
	}
	return ttl
}

func ProcessScores(facade ScoreFacade, ctx context.Context, date time.Time) (string, error) {
	return facade.ProcessScores(ctx, date)
}

func (sf *ScoreFacadeImpl) ProcessScores(ctx context.Context, date time.Time) (string, error) {
	scores, err := sf.loadScores(ctx, date)
	if err != nil {
		return "", err
	}

	gamesPerLine := 1
	if !user_agent.IsMobile(ctx) {
		gamesPerLine = 3
	}

	sorted := make([]*fetcher.FetchScoreResponse, len(scores))
	copy(sorted, scores)
	sort.Sort(fetcher.ByGameTime(sorted))

	return writer.NewPainter(gamesPerLine, date).Write(sorted)
}

func (sf *ScoreFacadeImpl) ProcessScoresCompact(ctx context.Context, date time.Time) (string, error) {
	scores, err := sf.loadScores(ctx, date)
	if err != nil {
		return "", err
	}
	return writer.WriteCompact(scores, date)
}

// loadScores reads the database first and falls back to the MLB API only when
// the requested date has no stored games.
func (sf *ScoreFacadeImpl) loadScores(ctx context.Context, date time.Time) ([]*fetcher.FetchScoreResponse, error) {
	scores, err := sf.scoresForDate(ctx, date)
	if err != nil {
		return nil, err
	}
	if len(scores) > 0 || sf.fallback == nil || sf.cache == nil {
		return scores, nil
	}

	key := fallbackDateKey(date)
	fallbackScores, err := sf.cache.getOrLoad(ctx, key, func(loadCtx context.Context) ([]*fetcher.FetchScoreResponse, error) {
		return sf.fetchFallback(loadCtx, date)
	})
	if err != nil {
		sf.logger.Warn().Err(err).Str("date", key).Msg("MLB API fallback failed; returning empty scoreboard")
		return nil, nil
	}
	return fallbackScores, nil
}

// fallbackDateKey uses the calendar date represented by date (the same fields
// mlbDayWindow uses), avoiding a timezone shift for UTC-midnight inputs.
func fallbackDateKey(date time.Time) string {
	return date.Format("2006-01-02")
}

func (sf *ScoreFacadeImpl) fetchFallback(ctx context.Context, date time.Time) ([]*fetcher.FetchScoreResponse, error) {
	responses, err := sf.fallback.FetchScoreDays(ctx, date)
	if err != nil {
		return nil, err
	}

	scores := make([]*fetcher.FetchScoreResponse, 0, len(responses))
	games := make([]repository.Game, 0, len(responses))
	innings := make([]repository.InningScore, 0, len(responses)*18)
	for i := range responses {
		response := responses[i]
		scores = append(scores, &response)
		game, gameInnings, ok := mapping.MapGame(response)
		if !ok {
			continue
		}
		games = append(games, game)
		innings = append(innings, gameInnings...)
	}

	if sf.writer != nil && len(games) > 0 {
		if err := sf.writer.UpsertGames(ctx, games, innings); err != nil {
			sf.logger.Warn().Err(err).Str("date", fallbackDateKey(date)).Msg("unable to persist fallback MLB games")
		}
	}
	return scores, nil
}

// scoresForDate loads the games whose start time falls on the Eastern calendar
// day of date. Dates outside the worker's synced window yield no games unless
// the upstream fallback is configured.
func (sf *ScoreFacadeImpl) scoresForDate(ctx context.Context, date time.Time) ([]*fetcher.FetchScoreResponse, error) {
	start, end := mlbDayWindow(date)
	games, err := sf.reader.ListGames(ctx, start, end)
	if err != nil {
		sf.logger.Error().Err(err).Time("start", start).Time("end", end).Msg("while listing MLB games")
		return nil, fmt.Errorf("listing MLB games: %w", err)
	}
	if len(games) == 0 {
		return nil, nil
	}

	innings, err := sf.reader.ListInnings(ctx, start, end)
	if err != nil {
		sf.logger.Error().Err(err).Time("start", start).Time("end", end).Msg("while listing MLB innings")
		return nil, fmt.Errorf("listing MLB innings: %w", err)
	}

	byGame := make(map[string][]repository.InningScore, len(games))
	for _, inning := range innings {
		byGame[inning.GameID] = append(byGame[inning.GameID], inning)
	}

	scores := make([]*fetcher.FetchScoreResponse, 0, len(games))
	for _, game := range games {
		scores = append(scores, scoreFromGame(game, byGame[game.ID]))
	}
	return scores, nil
}

func mlbDayWindow(date time.Time) (time.Time, time.Time) {
	year, month, day := date.Date()
	start := time.Date(year, month, day, 0, 0, 0, 0, easternLocation)
	return start, start.AddDate(0, 0, 1)
}

func scoreFromGame(game repository.Game, innings []repository.InningScore) *fetcher.FetchScoreResponse {
	byNumber := make(map[int]*fetcher.Inning, len(innings))
	for _, inning := range innings {
		existing, ok := byNumber[inning.Inning]
		if !ok {
			existing = &fetcher.Inning{Num: inning.Inning}
			byNumber[inning.Inning] = existing
		}
		switch inning.Half {
		case "away":
			existing.Away.Runs = inning.Runs
		case "home":
			existing.Home.Runs = inning.Runs
		}
	}
	numbers := make([]int, 0, len(byNumber))
	for number := range byNumber {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	inningList := make(fetcher.Innings, 0, len(numbers))
	for _, number := range numbers {
		inningList = append(inningList, *byNumber[number])
	}

	localStart := game.GameTime.In(easternLocation)
	gamePk, _ := strconv.Atoi(game.ID)

	return &fetcher.FetchScoreResponse{
		GamePk: gamePk,
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        game.CurrentInning,
				CurrentInningOrdinal: game.CurrentInningOrdinal,
				InningHalf:           game.InningHalf,
				Teams: fetcher.TeamStats{
					Away: fetcher.TeamStat{Runs: game.AwayScore, Hits: game.AwayHits, Errors: game.AwayErrors},
					Home: fetcher.TeamStat{Runs: game.HomeScore, Hits: game.HomeHits, Errors: game.HomeErrors},
				},
				Innings: inningList,
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{
				StatusCode:     game.StatusCode,
				CodedGameState: game.StatusCode,
				DetailedState:  game.DetailedState,
			},
			Teams: fetcher.Teams{
				Away: fetcher.TeamData{Abbreviation: game.AwayTeam, TeamName: game.AwayTeam, Name: game.AwayTeam},
				Home: fetcher.TeamData{Abbreviation: game.HomeTeam, TeamName: game.HomeTeam, Name: game.HomeTeam},
			},
			DateTime: fetcher.DateTime{
				DateTime: game.GameTime,
				Time:     localStart.Format("3:04"),
				AMPM:     localStart.Format("PM"),
			},
		},
	}
}

type (
	fallbackCacheEntry struct {
		scores    []*fetcher.FetchScoreResponse
		fetchedAt time.Time
	}

	fallbackFlight struct {
		done   chan struct{}
		scores []*fetcher.FetchScoreResponse
		err    error
	}

	fallbackCache struct {
		mu       sync.Mutex
		entries  map[string]fallbackCacheEntry
		inflight map[string]*fallbackFlight
		ttl      time.Duration
		maxItems int
		now      func() time.Time
	}
)

func newFallbackCache(ttl time.Duration, maxItems int) *fallbackCache {
	if ttl <= 0 {
		ttl = defaultFallbackCacheTTL
	}
	if maxItems <= 0 {
		maxItems = defaultFallbackCacheMaxItems
	}
	return &fallbackCache{
		entries:  make(map[string]fallbackCacheEntry),
		inflight: make(map[string]*fallbackFlight),
		ttl:      ttl,
		maxItems: maxItems,
		now:      time.Now,
	}
}

func (c *fallbackCache) currentTime() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *fallbackCache) getOrLoad(ctx context.Context, key string, load func(context.Context) ([]*fetcher.FetchScoreResponse, error)) ([]*fetcher.FetchScoreResponse, error) {
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && c.currentTime().Sub(entry.fetchedAt) < c.ttl {
		scores := entry.scores
		c.mu.Unlock()
		return scores, nil
	}
	if flight, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		select {
		case <-flight.done:
			return flight.scores, flight.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	flight := &fallbackFlight{done: make(chan struct{})}
	c.inflight[key] = flight
	c.mu.Unlock()

	scores, err := load(ctx)

	c.mu.Lock()
	if err == nil {
		c.entries[key] = fallbackCacheEntry{scores: scores, fetchedAt: c.currentTime()}
		c.evictLocked(key)
	}
	flight.scores, flight.err = scores, err
	delete(c.inflight, key)
	close(flight.done)
	c.mu.Unlock()
	return scores, err
}

func (c *fallbackCache) evictLocked(keepKey string) {
	if len(c.entries) <= c.maxItems {
		return
	}
	now := c.currentTime()
	for key, entry := range c.entries {
		if key == keepKey {
			continue
		}
		if now.Sub(entry.fetchedAt) >= c.ttl {
			delete(c.entries, key)
		}
	}
	for len(c.entries) > c.maxItems {
		oldestKey := ""
		var oldest time.Time
		for key, entry := range c.entries {
			if key == keepKey {
				continue
			}
			if oldestKey == "" || entry.fetchedAt.Before(oldest) {
				oldestKey = key
				oldest = entry.fetchedAt
			}
		}
		if oldestKey == "" {
			return
		}
		delete(c.entries, oldestKey)
	}
}
