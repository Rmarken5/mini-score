package facade

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeFallbackFetcher struct {
	mu        sync.Mutex
	calls     int
	dates     []time.Time
	responses []fetcher.FetchScoreResponse
	err       error
	started   chan struct{}
	release   chan struct{}
}

func (f *fakeFallbackFetcher) FetchScoreDays(_ context.Context, date time.Time) ([]fetcher.FetchScoreResponse, error) {
	f.mu.Lock()
	f.calls++
	f.dates = append(f.dates, date)
	responses := f.responses
	err := f.err
	started := f.started
	release := f.release
	f.mu.Unlock()

	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if release != nil {
		<-release
	}
	return responses, err
}

func (f *fakeFallbackFetcher) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type fakeWriter struct {
	mu      sync.Mutex
	calls   int
	games   []repository.Game
	innings []repository.InningScore
	err     error
}

func (f *fakeWriter) UpsertGames(_ context.Context, games []repository.Game, innings []repository.InningScore) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.err != nil {
		return f.err
	}
	f.games = append([]repository.Game(nil), games...)
	f.innings = append([]repository.InningScore(nil), innings...)
	return nil
}

func fallbackResponse(pk int, away, home, status, detail string, gameTime time.Time, awayRuns, homeRuns int) fetcher.FetchScoreResponse {
	return fetcher.FetchScoreResponse{
		GamePk: pk,
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        9,
				CurrentInningOrdinal: "9th",
				InningHalf:           "Top",
				Teams: fetcher.TeamStats{
					Away: fetcher.TeamStat{Runs: awayRuns, Hits: 6, Errors: 0},
					Home: fetcher.TeamStat{Runs: homeRuns, Hits: 8, Errors: 1},
				},
				Innings: fetcher.Innings{
					{Num: 1, Away: fetcher.Away{Runs: 1}, Home: fetcher.Home{Runs: 0}},
				},
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{StatusCode: status, DetailedState: detail},
			Teams: fetcher.Teams{
				Away: fetcher.TeamData{Abbreviation: away, TeamName: away},
				Home: fetcher.TeamData{Abbreviation: home, TeamName: home},
			},
			DateTime: fetcher.DateTime{DateTime: gameTime, Time: "1:05", AMPM: "PM"},
		},
	}
}

func TestFallback_UsedWhenDBEmptyAndPersisted(t *testing.T) {
	date := time.Date(2024, time.June, 15, 0, 0, 0, 0, time.UTC)
	gameTime := time.Date(2024, time.June, 15, 17, 5, 0, 0, time.UTC)
	upstream := &fakeFallbackFetcher{responses: []fetcher.FetchScoreResponse{
		fallbackResponse(777, "BOS", "NYY", "F", "Final", gameTime, 2, 3),
	}}
	writer := &fakeWriter{}
	facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, writer, upstream)

	compact, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jun, 15 2024\nBOS@NYY 2-3 Final\n", compact)
	assert.Equal(t, 1, upstream.callCount())
	require.Len(t, upstream.dates, 1)
	assert.Equal(t, "2024-06-15", upstream.dates[0].Format("2006-01-02"))
	require.Equal(t, 1, writer.calls)
	require.Len(t, writer.games, 1)
	assert.Equal(t, "777", writer.games[0].ID)
	assert.Equal(t, "BOS", writer.games[0].AwayTeam)
	assert.Equal(t, "NYY", writer.games[0].HomeTeam)
	assert.Equal(t, 2, writer.games[0].AwayScore)
	assert.Equal(t, 3, writer.games[0].HomeScore)
	assert.Len(t, writer.innings, 2)

	pretty, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, pretty, "BOS")
	assert.Contains(t, pretty, "NYY")
	assert.Equal(t, 1, upstream.callCount(), "second format request should reuse fallback cache")
}

func TestFallback_NotUsedWhenDatabaseHasGames(t *testing.T) {
	date := time.Date(2024, time.June, 15, 0, 0, 0, 0, time.UTC)
	gameTime := time.Date(2024, time.June, 15, 17, 5, 0, 0, time.UTC)
	reader := &fakeReader{games: []repository.Game{
		testGame("1", "NYM", "WSH", "F", "Final", gameTime, 0, 1),
	}}
	upstream := &fakeFallbackFetcher{responses: []fetcher.FetchScoreResponse{
		fallbackResponse(777, "BOS", "NYY", "F", "Final", gameTime, 2, 3),
	}}
	writer := &fakeWriter{}
	facade := newScoreFacadeWithFallback(zerolog.Nop(), reader, writer, upstream)

	out, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jun, 15 2024\nNYM@WSH 0-1 Final\n", out)
	assert.Equal(t, 0, upstream.callCount(), "fallback must not be called when DB has games")
	assert.Equal(t, 0, writer.calls)
}

func TestFallback_CachesEmptyResultsUntilTTLExpires(t *testing.T) {
	date := time.Date(2024, time.January, 15, 0, 0, 0, 0, time.UTC)
	now := time.Date(2024, time.January, 15, 12, 0, 0, 0, time.UTC)
	upstream := &fakeFallbackFetcher{responses: nil}
	facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, &fakeWriter{}, upstream)
	facade.cache.now = func() time.Time { return now }

	out, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jan, 15 2024\n", out)
	assert.Equal(t, 1, upstream.callCount())

	out, err = facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, out, "Jan, 15 2024")
	assert.Equal(t, 1, upstream.callCount(), "empty fallback result should be cached briefly")

	now = now.Add(defaultFallbackCacheTTL + time.Second)
	_, err = facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, 2, upstream.callCount(), "expired empty fallback result should be refetched")
}

func TestFallback_UpstreamErrorReturnsEmptyBoardAndIsRetried(t *testing.T) {
	date := time.Date(2024, time.June, 15, 0, 0, 0, 0, time.UTC)
	gameTime := time.Date(2024, time.June, 15, 17, 5, 0, 0, time.UTC)
	upstream := &fakeFallbackFetcher{err: errors.New("mlb api unavailable")}
	writer := &fakeWriter{}
	facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, writer, upstream)

	out, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err, "fallback failure should not fail the request")
	assert.Equal(t, "Jun, 15 2024\n", out)
	assert.Equal(t, 0, writer.calls)

	upstream.err = nil
	upstream.responses = []fetcher.FetchScoreResponse{
		fallbackResponse(777, "BOS", "NYY", "F", "Final", gameTime, 2, 3),
	}
	out, err = facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jun, 15 2024\nBOS@NYY 2-3 Final\n", out)
	assert.Equal(t, 2, upstream.callCount(), "upstream errors must not be cached")
	assert.Equal(t, 1, writer.calls)
}

func TestFallback_PersistErrorStillRenders(t *testing.T) {
	date := time.Date(2024, time.June, 15, 0, 0, 0, 0, time.UTC)
	gameTime := time.Date(2024, time.June, 15, 17, 5, 0, 0, time.UTC)
	upstream := &fakeFallbackFetcher{responses: []fetcher.FetchScoreResponse{
		fallbackResponse(777, "BOS", "NYY", "F", "Final", gameTime, 2, 3),
	}}
	writer := &fakeWriter{err: errors.New("db write failed")}
	facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, writer, upstream)

	out, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "Jun, 15 2024\nBOS@NYY 2-3 Final\n", out)
	assert.Equal(t, 1, writer.calls)
}

func TestFallback_CoalescesConcurrentMisses(t *testing.T) {
	date := time.Date(2024, time.June, 15, 0, 0, 0, 0, time.UTC)
	gameTime := time.Date(2024, time.June, 15, 17, 5, 0, 0, time.UTC)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	upstream := &fakeFallbackFetcher{
		responses: []fetcher.FetchScoreResponse{
			fallbackResponse(777, "BOS", "NYY", "F", "Final", gameTime, 2, 3),
		},
		started: started,
		release: release,
	}
	facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, &fakeWriter{}, upstream)

	const requests = 8
	var wg sync.WaitGroup
	errs := make(chan error, requests)
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := facade.ProcessScoresCompact(context.Background(), date)
			errs <- err
		}()
	}

	<-started
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, 1, upstream.callCount(), "concurrent DB misses should share one upstream request")
}

func TestFallbackCache_EvictsBoundedEntries(t *testing.T) {
	facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, &fakeWriter{}, &fakeFallbackFetcher{})
	facade.cache.maxItems = 2

	for i := 1; i <= 5; i++ {
		_, err := facade.cache.getOrLoad(context.Background(), time.Date(2024, time.June, i, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), func(context.Context) ([]*fetcher.FetchScoreResponse, error) {
			return nil, nil
		})
		require.NoError(t, err)
	}

	facade.cache.mu.Lock()
	size := len(facade.cache.entries)
	facade.cache.mu.Unlock()
	assert.LessOrEqual(t, size, 2)
}

func TestFallbackTTLFromEnv(t *testing.T) {
	t.Setenv(fallbackCacheTTLEnvVar, "")
	assert.Equal(t, defaultFallbackCacheTTL, fallbackTTLFromEnv())
	t.Setenv(fallbackCacheTTLEnvVar, "2m")
	assert.Equal(t, 2*time.Minute, fallbackTTLFromEnv())
	t.Setenv(fallbackCacheTTLEnvVar, "not-a-duration")
	assert.Equal(t, defaultFallbackCacheTTL, fallbackTTLFromEnv())
	t.Setenv(fallbackCacheTTLEnvVar, "0s")
	assert.Equal(t, defaultFallbackCacheTTL, fallbackTTLFromEnv())
}
