package facade

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/writer"
	"github.com/rmarken5/mini-score/service/internal/rest/user-agent"
)

const (
	defaultCacheTTL = 10 * time.Second
	cacheDateLayout = "2006-01-02"
)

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

	ScoreFacadeImpl struct {
		gameFetcher  fetcher.GameFetcher
		scoreFetcher fetcher.ScoreFetcher

		mu      sync.Mutex
		cache   map[string]scoreCacheEntry
		ttl     time.Duration
		now     func() time.Time
		eastern *time.Location
	}

	scoreCacheEntry struct {
		scores    []*fetcher.FetchScoreResponse
		fetchedAt time.Time
	}
)

var facadeEasternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

func NewScoreFacadeImpl(gameFetcher fetcher.GameFetcher, scoreFetcher fetcher.ScoreFetcher) *ScoreFacadeImpl {
	return &ScoreFacadeImpl{
		gameFetcher:  gameFetcher,
		scoreFetcher: scoreFetcher,
		cache:        make(map[string]scoreCacheEntry),
		ttl:          cacheTTLFromEnv(),
		now:          time.Now,
		eastern:      facadeEasternLocation,
	}
}

func cacheTTLFromEnv() time.Duration {
	raw := strings.TrimSpace(os.Getenv("MLB_CACHE_TTL"))
	if raw == "" {
		return defaultCacheTTL
	}
	ttl, err := time.ParseDuration(raw)
	if err != nil || ttl <= 0 {
		return defaultCacheTTL
	}
	return ttl
}

func ProcessScores(facade ScoreFacade, ctx context.Context, date time.Time) (string, error) {
	return facade.ProcessScores(ctx, date)
}

func (sf *ScoreFacadeImpl) ProcessScores(ctx context.Context, date time.Time) (string, error) {
	gamesPerLine := 1
	if !user_agent.IsMobile(ctx) {
		gamesPerLine = 3
	}

	scores, err := sf.cachedScores(ctx, date)
	if err != nil {
		return "", err
	}

	renderScores := make([]*fetcher.FetchScoreResponse, len(scores))
	copy(renderScores, scores)
	sort.Sort(fetcher.ByGameTime(renderScores))

	w := writer.NewPainter(gamesPerLine, date)
	s, err := w.Write(renderScores)
	if err != nil {
		return "", err
	}

	return s, nil
}

func (sf *ScoreFacadeImpl) ProcessScoresCompact(ctx context.Context, date time.Time) (string, error) {
	scores, err := sf.cachedScores(ctx, date)
	if err != nil {
		return "", err
	}

	return writer.WriteCompact(scores, date)
}

func (sf *ScoreFacadeImpl) cacheKey(date time.Time) string {
	loc := sf.eastern
	if loc == nil {
		loc = facadeEasternLocation
	}
	return date.In(loc).Format(cacheDateLayout)
}

func (sf *ScoreFacadeImpl) effectiveTTL() time.Duration {
	if sf.ttl <= 0 {
		return defaultCacheTTL
	}
	return sf.ttl
}

func (sf *ScoreFacadeImpl) clock() time.Time {
	if sf.now != nil {
		return sf.now()
	}
	return time.Now()
}

func (sf *ScoreFacadeImpl) cachedScores(ctx context.Context, date time.Time) ([]*fetcher.FetchScoreResponse, error) {
	key := sf.cacheKey(date)

	sf.mu.Lock()
	defer sf.mu.Unlock()

	if sf.cache == nil {
		sf.cache = make(map[string]scoreCacheEntry)
	}

	if entry, ok := sf.cache[key]; ok {
		if sf.clock().Sub(entry.fetchedAt) < sf.effectiveTTL() {
			return entry.scores, nil
		}
	}

	scores, err := sf.fetchScores(ctx, date)
	if err != nil {
		if entry, ok := sf.cache[key]; ok {
			// Stale-while-error: serve previously cached data if available.
			return entry.scores, nil
		}
		return nil, err
	}

	sf.cache[key] = scoreCacheEntry{
		scores:    scores,
		fetchedAt: sf.clock(),
	}
	return scores, nil
}

func (sf *ScoreFacadeImpl) bulkFetcher() (fetcher.ScoreboardFetcher, bool) {
	if bulk, ok := sf.gameFetcher.(fetcher.ScoreboardFetcher); ok {
		return bulk, true
	}
	if bulk, ok := sf.scoreFetcher.(fetcher.ScoreboardFetcher); ok {
		return bulk, true
	}
	return nil, false
}

func (sf *ScoreFacadeImpl) fetchScores(ctx context.Context, date time.Time) ([]*fetcher.FetchScoreResponse, error) {
	if bulk, ok := sf.bulkFetcher(); ok {
		raw, err := bulk.FetchScoreDays(ctx, date)
		if err != nil {
			return nil, err
		}
		scores := make([]*fetcher.FetchScoreResponse, len(raw))
		for i := range raw {
			scores[i] = &raw[i]
		}
		return scores, nil
	}

	return sf.fetchScoresPerGame(ctx, date)
}

func (sf *ScoreFacadeImpl) fetchScoresPerGame(ctx context.Context, date time.Time) ([]*fetcher.FetchScoreResponse, error) {
	games, err := sf.gameFetcher.FetchGames(ctx, date)
	if err != nil {
		return nil, err
	}

	scores := make([]*fetcher.FetchScoreResponse, len(games))
	fetchErrs := make([]error, len(games))
	var wg sync.WaitGroup
	for i, game := range games {
		wg.Add(1)
		go func(i int, game fetcher.Game) {
			defer wg.Done()
			score, err := sf.scoreFetcher.FetchScore(ctx, game)
			if err != nil {
				fetchErrs[i] = fmt.Errorf("fetching score for game %d: %w", game.GamePk, err)
				return
			}
			scores[i] = &score
		}(i, game)
	}
	wg.Wait()

	if err := errors.Join(fetchErrs...); err != nil {
		return nil, err
	}
	return scores, nil
}
