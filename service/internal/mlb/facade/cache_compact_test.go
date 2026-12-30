package facade

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	_ ScoreFacade        = (*ScoreFacadeImpl)(nil)
	_ CompactScoreFacade = (*ScoreFacadeImpl)(nil)
)

type fakeBulkFetcher struct {
	fetch func(ctx context.Context, date time.Time) ([]fetcher.FetchScoreResponse, error)
}

func (f fakeBulkFetcher) FetchGames(context.Context, time.Time) ([]fetcher.Game, error) {
	panic("legacy FetchGames should not be called on bulk path")
}

func (f fakeBulkFetcher) FetchScore(context.Context, fetcher.Game) (fetcher.FetchScoreResponse, error) {
	panic("legacy FetchScore should not be called on bulk path")
}

func (f fakeBulkFetcher) FetchScoreDays(ctx context.Context, date time.Time) ([]fetcher.FetchScoreResponse, error) {
	return f.fetch(ctx, date)
}

func bulkResponses(date time.Time) []fetcher.FetchScoreResponse {
	later := date.Add(5 * time.Hour)
	earlier := date.Add(2 * time.Hour)
	return []fetcher.FetchScoreResponse{
		*func() *fetcher.FetchScoreResponse {
			s := testScore("Zebras", "Aardvarks", 2, 1, later)
			return &s
		}(),
		*func() *fetcher.FetchScoreResponse {
			s := testScore("Bears", "Cats", 4, 3, earlier)
			return &s
		}(),
	}
}

func TestScoreFacadeImpl_BulkPath(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	var calls atomic.Int64
	f := fakeBulkFetcher{fetch: func(ctx context.Context, gotDate time.Time) ([]fetcher.FetchScoreResponse, error) {
		calls.Add(1)
		assert.Equal(t, "ctx-value", ctx.Value(ctxKey("k")))
		assert.Equal(t, "2024-07-04", gotDate.Format("2006-01-02"))
		return bulkResponses(date), nil
	}}

	facade := NewScoreFacadeImpl(f, nil)
	ctx := context.WithValue(context.Background(), ctxKey("k"), "ctx-value")
	out, err := ProcessScores(facade, ctx, date)
	require.NoError(t, err)
	assert.EqualValues(t, 1, calls.Load())
	assert.Contains(t, out, "Bears")
	assert.Contains(t, out, "Zebras")
	assert.Less(t, strings.Index(out, "Bears"), strings.Index(out, "Zebras"))
}

func TestScoreFacadeImpl_CompactAndPrettyShareCache(t *testing.T) {
	t.Setenv("MLB_CACHE_TTL", "1m")
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	var calls atomic.Int64
	f := fakeBulkFetcher{fetch: func(context.Context, time.Time) ([]fetcher.FetchScoreResponse, error) {
		calls.Add(1)
		return bulkResponses(date), nil
	}}
	facade := NewScoreFacadeImpl(f, nil)

	pretty, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, pretty, "Bears")

	compact, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimRight(compact, "\n"), "\n")
	assert.Equal(t, []string{
		"Jul, 04 2024",
		"Cats@Bears 3-4 Final",
		"Aardvarks@Zebras 1-2 Final",
	}, lines)
	assert.EqualValues(t, 1, calls.Load(), "compact render should reuse cached scores")
}

func TestScoreFacadeImpl_CacheTTLExpiry(t *testing.T) {
	t.Setenv("MLB_CACHE_TTL", "10s")
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	now := date
	var calls atomic.Int64
	f := fakeBulkFetcher{fetch: func(context.Context, time.Time) ([]fetcher.FetchScoreResponse, error) {
		calls.Add(1)
		return bulkResponses(date), nil
	}}
	facade := NewScoreFacadeImpl(f, nil)
	facade.now = func() time.Time { return now }

	_, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.EqualValues(t, 1, calls.Load())

	now = now.Add(9 * time.Second)
	_, err = facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.EqualValues(t, 1, calls.Load(), "within TTL should use cache")

	now = now.Add(2 * time.Second)
	_, err = facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.EqualValues(t, 2, calls.Load(), "after TTL should refresh")
}

func TestScoreFacadeImpl_CoalescesConcurrentRefreshes(t *testing.T) {
	t.Setenv("MLB_CACHE_TTL", "1m")
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	var calls atomic.Int64
	started := make(chan struct{})
	release := make(chan struct{})
	f := fakeBulkFetcher{fetch: func(context.Context, time.Time) ([]fetcher.FetchScoreResponse, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return bulkResponses(date), nil
	}}
	facade := NewScoreFacadeImpl(f, nil)

	const requests = 12
	var wg sync.WaitGroup
	errs := make(chan error, requests)
	outs := make(chan string, requests)
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var out string
			var err error
			if i%2 == 0 {
				out, err = facade.ProcessScores(context.Background(), date)
			} else {
				out, err = facade.ProcessScoresCompact(context.Background(), date)
			}
			outs <- out
			errs <- err
		}(i)
	}

	<-started
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	close(outs)

	for err := range errs {
		require.NoError(t, err)
	}
	for out := range outs {
		assert.Contains(t, out, "Jul, 04 2024")
	}
	assert.EqualValues(t, 1, calls.Load(), "concurrent requests should share one refresh")
}

func TestScoreFacadeImpl_StaleOnError(t *testing.T) {
	t.Setenv("MLB_CACHE_TTL", "10s")
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	now := date
	var calls atomic.Int64
	sentinel := errors.New("upstream down")
	fail := false
	f := fakeBulkFetcher{fetch: func(context.Context, time.Time) ([]fetcher.FetchScoreResponse, error) {
		calls.Add(1)
		if fail {
			return nil, sentinel
		}
		return bulkResponses(date), nil
	}}
	facade := NewScoreFacadeImpl(f, nil)
	facade.now = func() time.Time { return now }

	out, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, out, "Bears")
	assert.EqualValues(t, 1, calls.Load())

	now = now.Add(11 * time.Second)
	fail = true
	out, err = facade.ProcessScores(context.Background(), date)
	require.NoError(t, err, "stale cache should be served when upstream fails")
	assert.Contains(t, out, "Bears")
	assert.EqualValues(t, 2, calls.Load())

	compact, err := facade.ProcessScoresCompact(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, compact, "Cats@Bears")
	assert.EqualValues(t, 3, calls.Load(), "failed refresh should not be cached")
}

func TestScoreFacadeImpl_ErrorWhenNoCache(t *testing.T) {
	t.Setenv("MLB_CACHE_TTL", "10s")
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	sentinel := errors.New("upstream down")
	var calls atomic.Int64
	fail := true
	f := fakeBulkFetcher{fetch: func(context.Context, time.Time) ([]fetcher.FetchScoreResponse, error) {
		calls.Add(1)
		if fail {
			return nil, sentinel
		}
		return bulkResponses(date), nil
	}}
	facade := NewScoreFacadeImpl(f, nil)

	out, err := facade.ProcessScores(context.Background(), date)
	require.Error(t, err)
	assert.ErrorIs(t, err, sentinel)
	assert.Empty(t, out)
	assert.EqualValues(t, 1, calls.Load())

	// Errors must not be cached; a later success should be fetched and cached.
	fail = false
	out, err = facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, out, "Bears")
	assert.EqualValues(t, 2, calls.Load())
}

func TestCacheTTLFromEnv(t *testing.T) {
	t.Run("default when unset", func(t *testing.T) {
		t.Setenv("MLB_CACHE_TTL", "")
		assert.Equal(t, 10*time.Second, cacheTTLFromEnv())
	})
	t.Run("parses duration", func(t *testing.T) {
		t.Setenv("MLB_CACHE_TTL", "250ms")
		assert.Equal(t, 250*time.Millisecond, cacheTTLFromEnv())
	})
	t.Run("invalid falls back", func(t *testing.T) {
		t.Setenv("MLB_CACHE_TTL", "not-a-duration")
		assert.Equal(t, 10*time.Second, cacheTTLFromEnv())
	})
	t.Run("zero or negative falls back", func(t *testing.T) {
		t.Setenv("MLB_CACHE_TTL", "0s")
		assert.Equal(t, 10*time.Second, cacheTTLFromEnv())
		t.Setenv("MLB_CACHE_TTL", "-5s")
		assert.Equal(t, 10*time.Second, cacheTTLFromEnv())
	})
}

func TestScoreFacadeImpl_SlowRefreshDoesNotBlockOtherDates(t *testing.T) {
	t.Setenv("MLB_CACHE_TTL", "1m")
	dateA := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	dateB := time.Date(2024, time.July, 5, 0, 0, 0, 0, time.UTC)
	started := make(chan struct{})
	release := make(chan struct{})
	var callsA, callsB atomic.Int64
	f := fakeBulkFetcher{fetch: func(_ context.Context, date time.Time) ([]fetcher.FetchScoreResponse, error) {
		switch date.Format("2006-01-02") {
		case "2024-07-04":
			if callsA.Add(1) == 1 {
				close(started)
			}
			<-release
		case "2024-07-05":
			callsB.Add(1)
		}
		return bulkResponses(date), nil
	}}
	facade := NewScoreFacadeImpl(f, nil)

	_, err := facade.ProcessScores(context.Background(), dateB)
	require.NoError(t, err)

	slowDone := make(chan error, 1)
	go func() {
		_, err := facade.ProcessScores(context.Background(), dateA)
		slowDone <- err
	}()
	<-started

	fastDone := make(chan struct{})
	go func() {
		_, err := facade.ProcessScores(context.Background(), dateB)
		if err == nil {
			close(fastDone)
		}
	}()

	select {
	case <-fastDone:
	case <-time.After(2 * time.Second):
		t.Fatal("cached request for another date was blocked by a slow refresh")
	}
	assert.EqualValues(t, 1, callsB.Load(), "cached date should be served without refetching")

	close(release)
	require.NoError(t, <-slowDone)
}

func TestScoreFacadeImpl_CacheIsBounded(t *testing.T) {
	t.Setenv("MLB_CACHE_TTL", "1m")
	var calls atomic.Int64
	f := fakeBulkFetcher{fetch: func(_ context.Context, date time.Time) ([]fetcher.FetchScoreResponse, error) {
		calls.Add(1)
		return bulkResponses(date), nil
	}}
	facade := NewScoreFacadeImpl(f, nil)
	facade.maxItems = 3

	for i := 1; i <= 6; i++ {
		date := time.Date(2024, time.July, i, 0, 0, 0, 0, time.UTC)
		_, err := facade.ProcessScores(context.Background(), date)
		require.NoError(t, err)
	}

	facade.mu.Lock()
	size := len(facade.cache)
	facade.mu.Unlock()
	assert.LessOrEqual(t, size, 3)
	assert.EqualValues(t, 6, calls.Load())

	// The most recent entry stays cached.
	_, err := facade.ProcessScores(context.Background(), time.Date(2024, time.July, 6, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.EqualValues(t, 6, calls.Load())
}
