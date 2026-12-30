package facade

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeGameFetcher struct {
	fetch func(ctx context.Context, date time.Time) ([]fetcher.Game, error)
}

func (f fakeGameFetcher) FetchGames(ctx context.Context, date time.Time) ([]fetcher.Game, error) {
	return f.fetch(ctx, date)
}

type fakeScoreFetcher struct {
	fetch func(ctx context.Context, game fetcher.Game) (fetcher.FetchScoreResponse, error)
}

func (f fakeScoreFetcher) FetchScore(ctx context.Context, game fetcher.Game) (fetcher.FetchScoreResponse, error) {
	return f.fetch(ctx, game)
}

func testScore(home, away string, homeRuns, awayRuns int, gameTime time.Time) fetcher.FetchScoreResponse {
	innings := make(fetcher.Innings, 9)
	for i := range innings {
		innings[i] = fetcher.Inning{Num: i + 1}
	}
	return fetcher.FetchScoreResponse{
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        9,
				CurrentInningOrdinal: "9th",
				InningHalf:           "Top",
				Teams: fetcher.TeamStats{
					Home: fetcher.TeamStat{Runs: homeRuns, Hits: 7, Errors: 1},
					Away: fetcher.TeamStat{Runs: awayRuns, Hits: 5, Errors: 0},
				},
				Innings: innings,
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{StatusCode: "F", DetailedState: "Final"},
			Teams: fetcher.Teams{
				Home: fetcher.TeamData{Abbreviation: home, TeamName: home},
				Away: fetcher.TeamData{Abbreviation: away, TeamName: away},
			},
			DateTime: fetcher.DateTime{DateTime: gameTime, Time: "1:05", AMPM: "PM"},
		},
	}
}

type ctxKey string

func TestScoreFacadeImpl_ProcessScores_Success(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	later := date.Add(5 * time.Hour)
	earlier := date.Add(2 * time.Hour)

	gameFetcher := fakeGameFetcher{
		fetch: func(ctx context.Context, gotDate time.Time) ([]fetcher.Game, error) {
			assert.Equal(t, date, gotDate)
			assert.Equal(t, "ctx-value", ctx.Value(ctxKey("k")))
			return []fetcher.Game{
				{GamePk: 2, Link: "/game/2"},
				{GamePk: 1, Link: "/game/1"},
			}, nil
		},
	}
	scoreFetcher := fakeScoreFetcher{
		fetch: func(ctx context.Context, game fetcher.Game) (fetcher.FetchScoreResponse, error) {
			assert.Equal(t, "ctx-value", ctx.Value(ctxKey("k")))
			if game.GamePk == 2 {
				return testScore("Zebras", "Aardvarks", 2, 1, later), nil
			}
			return testScore("Bears", "Cats", 4, 3, earlier), nil
		},
	}

	facade := NewScoreFacadeImpl(gameFetcher, scoreFetcher)
	ctx := context.WithValue(context.Background(), ctxKey("k"), "ctx-value")
	out, err := ProcessScores(facade, ctx, date)
	require.NoError(t, err)

	assert.Contains(t, out, "Jul, 04 2024")
	assert.Contains(t, out, "Bears")
	assert.Contains(t, out, "Zebras")
	// Earlier game is rendered first.
	assert.Less(t, strings.Index(out, "Bears"), strings.Index(out, "Zebras"))
	assert.Less(t, strings.Index(out, "Cats"), strings.Index(out, "Aardvarks"))
}

func TestScoreFacadeImpl_ProcessScores_GameFetchError(t *testing.T) {
	sentinel := errors.New("schedule unavailable")
	facade := NewScoreFacadeImpl(
		fakeGameFetcher{fetch: func(context.Context, time.Time) ([]fetcher.Game, error) {
			return nil, sentinel
		}},
		fakeScoreFetcher{fetch: func(context.Context, fetcher.Game) (fetcher.FetchScoreResponse, error) {
			t.Fatal("score fetcher should not be called when game fetch fails")
			return fetcher.FetchScoreResponse{}, nil
		}},
	)

	out, err := facade.ProcessScores(context.Background(), time.Now())
	require.Error(t, err)
	assert.ErrorIs(t, err, sentinel)
	assert.Empty(t, out)
}

func TestScoreFacadeImpl_ProcessScores_ScoreFetchErrorPropagated(t *testing.T) {
	sentinel := errors.New("score unavailable")
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)

	facade := NewScoreFacadeImpl(
		fakeGameFetcher{fetch: func(context.Context, time.Time) ([]fetcher.Game, error) {
			return []fetcher.Game{
				{GamePk: 1, Link: "/game/1"},
				{GamePk: 2, Link: "/game/2"},
			}, nil
		}},
		fakeScoreFetcher{fetch: func(_ context.Context, game fetcher.Game) (fetcher.FetchScoreResponse, error) {
			if game.GamePk == 2 {
				return fetcher.FetchScoreResponse{}, sentinel
			}
			return testScore("Bears", "Cats", 4, 3, date), nil
		}},
	)

	out, err := facade.ProcessScores(context.Background(), date)
	require.Error(t, err)
	assert.ErrorIs(t, err, sentinel)
	assert.Contains(t, err.Error(), "game 2")
	assert.Empty(t, out, "failed fetch should not render a zero-value game")
}

func TestScoreFacadeImpl_ProcessScores_AllScoreFetchErrorsJoined(t *testing.T) {
	errOne := errors.New("first failure")
	errTwo := errors.New("second failure")
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)

	facade := NewScoreFacadeImpl(
		fakeGameFetcher{fetch: func(context.Context, time.Time) ([]fetcher.Game, error) {
			return []fetcher.Game{
				{GamePk: 1, Link: "/game/1"},
				{GamePk: 2, Link: "/game/2"},
			}, nil
		}},
		fakeScoreFetcher{fetch: func(_ context.Context, game fetcher.Game) (fetcher.FetchScoreResponse, error) {
			if game.GamePk == 1 {
				return fetcher.FetchScoreResponse{}, errOne
			}
			return fetcher.FetchScoreResponse{}, errTwo
		}},
	)

	out, err := facade.ProcessScores(context.Background(), date)
	require.Error(t, err)
	assert.ErrorIs(t, err, errOne)
	assert.ErrorIs(t, err, errTwo)
	assert.Empty(t, out)
}

func TestScoreFacadeImpl_ProcessScores_ConcurrentFetches(t *testing.T) {
	const gameCount = 50
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)

	games := make([]fetcher.Game, gameCount)
	for i := range games {
		games[i] = fetcher.Game{GamePk: i + 1, Link: fmt.Sprintf("/game/%d", i+1)}
	}

	var fetchCalls atomic.Int64
	facade := NewScoreFacadeImpl(
		fakeGameFetcher{fetch: func(context.Context, time.Time) ([]fetcher.Game, error) {
			return games, nil
		}},
		fakeScoreFetcher{fetch: func(_ context.Context, game fetcher.Game) (fetcher.FetchScoreResponse, error) {
			fetchCalls.Add(1)
			t := date.Add(time.Duration(game.GamePk) * time.Minute)
			return testScore(fmt.Sprintf("Home%02d", game.GamePk), fmt.Sprintf("Away%02d", game.GamePk), game.GamePk, 0, t), nil
		}},
	)

	out, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.EqualValues(t, gameCount, fetchCalls.Load())
	for i := 1; i <= gameCount; i++ {
		assert.Contains(t, out, fmt.Sprintf("Home%02d", i))
		assert.Contains(t, out, fmt.Sprintf("Away%02d", i))
	}
}

func TestScoreFacadeImpl_ProcessScores_NoGames(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	facade := NewScoreFacadeImpl(
		fakeGameFetcher{fetch: func(context.Context, time.Time) ([]fetcher.Game, error) {
			return nil, nil
		}},
		fakeScoreFetcher{fetch: func(context.Context, fetcher.Game) (fetcher.FetchScoreResponse, error) {
			t.Fatal("score fetcher should not be called when there are no games")
			return fetcher.FetchScoreResponse{}, nil
		}},
	)

	out, err := facade.ProcessScores(context.Background(), date)
	require.NoError(t, err)
	assert.Contains(t, out, "Jul, 04 2024")
}
