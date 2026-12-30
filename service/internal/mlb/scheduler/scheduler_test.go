package scheduler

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

type fakeFetcher struct {
	mu       sync.Mutex
	calls    int
	start    time.Time
	end      time.Time
	response []fetcher.FetchScoreResponse
	err      error
}

func (f *fakeFetcher) FetchScoreRange(_ context.Context, start, end time.Time) ([]fetcher.FetchScoreResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.start = start
	f.end = end
	if f.err != nil {
		return nil, f.err
	}
	return f.response, nil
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

func testResponse(pk int, away, home string, awayRuns, homeRuns int, status, detail string, gameTime time.Time) fetcher.FetchScoreResponse {
	return fetcher.FetchScoreResponse{
		GamePk: pk,
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        5,
				CurrentInningOrdinal: "5th",
				InningHalf:           "Top",
				Teams: fetcher.TeamStats{
					Away: fetcher.TeamStat{Runs: awayRuns, Hits: 4, Errors: 1},
					Home: fetcher.TeamStat{Runs: homeRuns, Hits: 6, Errors: 0},
				},
				Innings: fetcher.Innings{
					{Num: 1, Away: fetcher.Away{Runs: awayRuns}, Home: fetcher.Home{Runs: homeRuns}},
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

func TestPoll_WritesOnlyChangedGamesAndUsesEasternWindow(t *testing.T) {
	now := time.Date(2024, time.July, 4, 15, 0, 0, 0, time.UTC) // 11:00 EDT
	gameTime := time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)
	gameA := testResponse(1, "NYM", "WSH", 0, 1, "F", "Final", gameTime)
	gameB := testResponse(2, "MIA", "PHI", 2, 3, "I", "In Progress", gameTime.Add(time.Hour))

	fetch := &fakeFetcher{response: []fetcher.FetchScoreResponse{gameA, gameB}}
	writer := &fakeWriter{}
	sch := New(zerolog.Nop(), fetch, writer)
	sch.now = func() time.Time { return now }

	require.NoError(t, sch.Poll(context.Background()))
	// Window is yesterday..tomorrow in Eastern time (EDT = UTC-4).
	assert.True(t, fetch.start.Equal(time.Date(2024, time.July, 3, 4, 0, 0, 0, time.UTC)), "window start was %s", fetch.start)
	assert.True(t, fetch.end.Equal(time.Date(2024, time.July, 5, 4, 0, 0, 0, time.UTC)), "window end was %s", fetch.end)
	require.Equal(t, 1, writer.calls)
	require.Len(t, writer.games, 2)
	assert.Equal(t, "1", writer.games[0].ID)
	assert.Equal(t, "NYM", writer.games[0].AwayTeam)
	assert.Equal(t, "WSH", writer.games[0].HomeTeam)
	assert.Equal(t, 1, writer.games[0].HomeScore)
	assert.Equal(t, "Final", writer.games[0].DetailedState)
	assert.Len(t, writer.innings, 4, "two innings rows per game")

	// Unchanged poll performs no writes.
	require.NoError(t, sch.Poll(context.Background()))
	assert.Equal(t, 1, writer.calls)

	// Only the changed game is persisted.
	gameB.LiveData.Linescore.Teams.Home.Runs = 4
	fetch.response = []fetcher.FetchScoreResponse{gameA, gameB}
	require.NoError(t, sch.Poll(context.Background()))
	require.Equal(t, 2, writer.calls)
	require.Len(t, writer.games, 1)
	assert.Equal(t, "2", writer.games[0].ID)
	assert.Equal(t, 4, writer.games[0].HomeScore)
	assert.Len(t, writer.innings, 2)
	assert.Equal(t, "2", writer.innings[0].GameID)

	// A game disappearing from the window is pruned without a write.
	fetch.response = []fetcher.FetchScoreResponse{gameA}
	require.NoError(t, sch.Poll(context.Background()))
	assert.Equal(t, 2, writer.calls)
}

func TestPoll_RetriesAfterErrors(t *testing.T) {
	setup := func() (*Scheduler, *fakeFetcher, *fakeWriter) {
		fetch := &fakeFetcher{response: []fetcher.FetchScoreResponse{
			testResponse(1, "NYM", "WSH", 0, 1, "F", "Final", time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)),
		}}
		writer := &fakeWriter{}
		sch := New(zerolog.Nop(), fetch, writer)
		sch.now = func() time.Time { return time.Date(2024, time.July, 4, 15, 0, 0, 0, time.UTC) }
		return sch, fetch, writer
	}

	t.Run("fetch error", func(t *testing.T) {
		sch, fetch, writer := setup()
		fetch.err = errors.New("upstream down")
		err := sch.Poll(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "fetching MLB scoreboard")
		assert.Equal(t, 0, writer.calls)

		fetch.err = nil
		require.NoError(t, sch.Poll(context.Background()))
		assert.Equal(t, 1, writer.calls)
	})

	t.Run("write error is retried", func(t *testing.T) {
		sch, _, writer := setup()
		writer.err = errors.New("db down")
		err := sch.Poll(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "persisting MLB games")

		writer.err = nil
		require.NoError(t, sch.Poll(context.Background()))
		assert.Equal(t, 2, writer.calls, "failed write must be retried on the next poll")
	})
}

func TestPoll_SkipsIncompleteResponses(t *testing.T) {
	gameTime := time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)
	missingTeam := testResponse(2, "", "WSH", 0, 1, "F", "Final", gameTime)
	badPk := testResponse(0, "NYM", "WSH", 0, 1, "F", "Final", gameTime)
	missingTime := testResponse(3, "NYM", "WSH", 0, 1, "F", "Final", time.Time{})
	valid := testResponse(4, "NYM", "WSH", 0, 1, "F", "Final", gameTime)

	fetch := &fakeFetcher{response: []fetcher.FetchScoreResponse{missingTeam, badPk, missingTime, valid}}
	writer := &fakeWriter{}
	sch := New(zerolog.Nop(), fetch, writer)
	sch.now = func() time.Time { return time.Date(2024, time.July, 4, 15, 0, 0, 0, time.UTC) }

	require.NoError(t, sch.Poll(context.Background()))
	require.Equal(t, 1, writer.calls)
	require.Len(t, writer.games, 1)
	assert.Equal(t, "4", writer.games[0].ID)
}

func TestRun_PollsUntilCanceled(t *testing.T) {
	fetch := &fakeFetcher{response: nil}
	writer := &fakeWriter{}
	sch := New(zerolog.Nop(), fetch, writer)
	sch.pollInterval = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sch.Run(ctx)
		close(done)
	}()

	require.Eventually(t, func() bool {
		fetch.mu.Lock()
		defer fetch.mu.Unlock()
		return fetch.calls >= 2
	}, time.Second, 5*time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}

func TestParsePollInterval(t *testing.T) {
	assert.Equal(t, 10*time.Second, parsePollInterval(""))
	assert.Equal(t, 30*time.Second, parsePollInterval("30s"))
	assert.Equal(t, 10*time.Second, parsePollInterval("not-a-duration"))
	assert.Equal(t, 10*time.Second, parsePollInterval("0s"))
	assert.Equal(t, 10*time.Second, parsePollInterval("-5s"))
}

func TestPollIntervalFromEnv(t *testing.T) {
	t.Setenv("MLB_POLL_INTERVAL", "45s")
	assert.Equal(t, 45*time.Second, PollIntervalFromEnv())
	t.Setenv("MLB_POLL_INTERVAL", "")
	assert.Equal(t, 10*time.Second, PollIntervalFromEnv())
}
