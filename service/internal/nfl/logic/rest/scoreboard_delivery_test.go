package rest

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/general"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestScores_PrintScoreboardCompact(t *testing.T) {
	date := time.Date(2025, time.September, 8, 0, 0, 0, 0, time.UTC)
	finalStart := time.Date(2025, time.September, 8, 15, 0, 0, 0, time.UTC)
	liveStart := time.Date(2025, time.September, 8, 16, 0, 0, 0, time.UTC)
	scheduledStart := time.Date(2025, time.September, 8, 17, 0, 0, 0, time.UTC)

	scores := Scores{
		{
			gameID: "live",
			awayTeam: team{
				name:   "BUF",
				scores: []string{"7", "10"},
			},
			homeTeam: team{
				name:   "KC",
				scores: []string{"7", "13"},
			},
			quarter:   "4",
			gameClock: "05:43",
			startTime: liveStart,
		},
		{
			gameID: "final",
			awayTeam: team{
				name:   "SF",
				scores: []string{"7", "7", "7"},
			},
			homeTeam: team{
				name:   "DAL",
				scores: []string{"7", "7", "0"},
			},
			quarter:   "F",
			gameClock: "Final",
			startTime: finalStart,
		},
		{
			gameID: "scheduled",
			awayTeam: team{
				name: "BAL",
			},
			homeTeam: team{
				name: "CIN",
			},
			quarter:   "",
			gameClock: "Thu, 8:15 PM",
			startTime: scheduledStart,
		},
	}

	buf := bytes.Buffer{}
	require.NoError(t, scores.PrintScoreboardCompact(&buf, date))
	want := "Sep 08 2025\nSF@DAL 21-14 Final\nBUF@KC 17-20 Q4 05:43\nBAL@CIN 0-0 Thu, 8:15 PM\n"
	assert.Equal(t, want, buf.String())
	assert.Equal(t, "live", scores[0].gameID, "PrintScoreboardCompact must not reorder the receiver")

	t.Run("empty schedule", func(t *testing.T) {
		buf := bytes.Buffer{}
		require.NoError(t, Scores{}.PrintScoreboardCompact(&buf, date))
		assert.Equal(t, "Sep 08 2025\n", buf.String())
	})

	t.Run("invalid quarter score counts as zero", func(t *testing.T) {
		buf := bytes.Buffer{}
		bad := Scores{{
			gameID: "bad",
			awayTeam: team{
				name:   "NYJ",
				scores: []string{"x", "3"},
			},
			homeTeam: team{
				name:   "NE",
				scores: []string{"7"},
			},
			quarter:   "F",
			gameClock: "Final",
			startTime: finalStart,
		}}
		require.NoError(t, bad.PrintScoreboardCompact(&buf, date))
		assert.Equal(t, "Sep 08 2025\nNYJ@NE 3-7 Final\n", buf.String())
	})
}

func TestBuildScoreFromDB_IndexesScoresByGameAndTeam(t *testing.T) {
	gameTime1 := time.Date(2025, time.September, 8, 15, 0, 0, 0, time.UTC)
	gameTime2 := time.Date(2025, time.September, 9, 15, 0, 0, 0, time.UTC)
	gameTime3 := time.Date(2025, time.September, 10, 15, 0, 0, 0, time.UTC)

	games := []repository.Game{
		{ID: "g1", AwayTeam: "BUF", HomeTeam: "KC", Quarter: "4", GameClock: "05:43", GameTime: gameTime1},
		{ID: "g2", AwayTeam: "BUF", HomeTeam: "KC", Quarter: "F", GameClock: "", GameTime: gameTime2},
		{ID: "g3", AwayTeam: "SF", HomeTeam: "DAL", Quarter: "", GameClock: "Sun, 1:00 PM", GameTime: gameTime3},
	}
	gts := []repository.GameTeamQuarterScore{
		{GameID: "g1", TeamAbbreviation: "BUF", Score: "7"},
		{GameID: "g2", TeamAbbreviation: "BUF", Score: "14"},
		{GameID: "g1", TeamAbbreviation: "KC", Score: "3"},
		{GameID: "g1", TeamAbbreviation: "BUF", Score: "10"},
		{GameID: "g2", TeamAbbreviation: "KC", Score: "21"},
	}

	got := buildScoreFromDB(gts, games)
	want := Scores{
		{
			gameID: "g1",
			awayTeam: team{
				name:   "BUF",
				scores: []string{"7", "10"},
			},
			homeTeam: team{
				name:   "KC",
				scores: []string{"3"},
			},
			quarter:   "4",
			gameClock: "05:43",
			startTime: gameTime1,
		},
		{
			gameID: "g2",
			awayTeam: team{
				name:   "BUF",
				scores: []string{"14"},
			},
			homeTeam: team{
				name:   "KC",
				scores: []string{"21"},
			},
			quarter:   "F",
			gameClock: gameTime2.Local().Format(gameTimeFormat),
			startTime: gameTime2,
		},
		{
			gameID: "g3",
			awayTeam: team{
				name:   "SF",
				scores: []string{},
			},
			homeTeam: team{
				name:   "DAL",
				scores: []string{},
			},
			quarter:   "",
			gameClock: "Sun, 1:00 PM",
			startTime: gameTime3,
		},
	}
	require.Equal(t, want, got)
	require.NotNil(t, got[2].awayTeam.scores)
	require.NotNil(t, got[2].homeTeam.scores)
}

func TestScoreboardCacheTTLFromEnv(t *testing.T) {
	testCases := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{name: "unset default", value: "", want: defaultScoreboardCacheTTL},
		{name: "duration", value: "5s", want: 5 * time.Second},
		{name: "milliseconds", value: "250ms", want: 250 * time.Millisecond},
		{name: "bare seconds", value: "3", want: 3 * time.Second},
		{name: "trimmed", value: " 4s ", want: 4 * time.Second},
		{name: "zero falls back", value: "0s", want: defaultScoreboardCacheTTL},
		{name: "negative falls back", value: "-1s", want: defaultScoreboardCacheTTL},
		{name: "invalid falls back", value: "not-a-duration", want: defaultScoreboardCacheTTL},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(scoreboardCacheTTLEnv, tc.value)
			assert.Equal(t, tc.want, scoreboardCacheTTLFromEnv())
		})
	}

	t.Run("constructor reads env", func(t *testing.T) {
		t.Setenv(scoreboardCacheTTLEnv, "7s")
		c := NewScoreboardFacade(zerolog.Nop(), nil)
		assert.Equal(t, 7*time.Second, c.cacheTTL)
	})
}

func TestController_GetScoreboardForDateCache(t *testing.T) {
	base := time.Date(2025, time.September, 10, 0, 0, 0, 0, time.UTC)
	sameWeek := base.AddDate(0, 0, 1)
	if !general.StartTime(base).Equal(general.StartTime(sameWeek)) {
		sameWeek = base.AddDate(0, 0, -1)
	}
	require.True(t, general.StartTime(base).Equal(general.StartTime(sameWeek)), "test dates must share an NFL week")

	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	controller := gomock.NewController(t)
	repo := repository.NewMockRepository(controller)
	c := &Controller{
		logger:   zerolog.Nop(),
		repo:     repo,
		cacheTTL: time.Minute,
		now:      func() time.Time { return now },
	}

	games := []repository.Game{{ID: "g1", AwayTeam: "BUF", HomeTeam: "KC", Quarter: "4", GameClock: "05:43", GameTime: base}}
	gts := []repository.GameTeamQuarterScore{{GameID: "g1", TeamAbbreviation: "BUF", Score: "7"}}

	repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(gts, nil)
	repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(games, nil)

	first, err := c.GetScoreboardForDate(base)
	require.NoError(t, err)
	require.Len(t, first, 1)

	first[0].gameClock = "mutated"

	second, err := c.GetScoreboardForDate(sameWeek)
	require.NoError(t, err)
	require.Len(t, second, 1)
	assert.Equal(t, "05:43", second[0].gameClock, "cache hits must not share mutable score slices")

	now = now.Add(2 * time.Minute)
	repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(gts, nil)
	repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(games, nil)

	third, err := c.GetScoreboardForDate(sameWeek)
	require.NoError(t, err)
	require.Len(t, third, 1)
}

func TestController_GetScoreboardForDateDoesNotCacheErrors(t *testing.T) {
	date := time.Date(2025, time.September, 10, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)

	t.Run("quarter score error not cached", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		c := &Controller{
			logger:   zerolog.Nop(),
			repo:     repo,
			cacheTTL: time.Minute,
			now:      func() time.Time { return now },
		}

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, errors.New("boom"))
		_, err := c.GetScoreboardForDate(date)
		require.Error(t, err)
		require.Contains(t, err.Error(), "boom")

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", AwayTeam: "A", HomeTeam: "B", GameClock: "Final", GameTime: date}}, nil)
		scores, err := c.GetScoreboardForDate(date)
		require.NoError(t, err)
		assert.Len(t, scores, 1)
	})

	t.Run("games error not cached", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		c := &Controller{
			logger:   zerolog.Nop(),
			repo:     repo,
			cacheTTL: time.Minute,
			now:      func() time.Time { return now },
		}

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(nil, errors.New("boom"))
		_, err := c.GetScoreboardForDate(date)
		require.Error(t, err)
		require.Contains(t, err.Error(), "boom")

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(nil, nil)
		scores, err := c.GetScoreboardForDate(date)
		require.NoError(t, err)
		assert.Empty(t, scores)
	})
}

func TestController_GetScoreboardForDateHandlesNoGames(t *testing.T) {
	date := time.Date(2025, time.September, 10, 0, 0, 0, 0, time.UTC)

	t.Run("quarter scores ErrNoGames is treated as empty", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return([]repository.Game{{ID: "g1", AwayTeam: "BUF", HomeTeam: "KC", GameClock: "Final", GameTime: date}}, nil)

		scores, err := c.GetScoreboardForDate(date)
		require.NoError(t, err)
		require.Len(t, scores, 1)
		assert.Empty(t, scores[0].awayTeam.scores)
		assert.Empty(t, scores[0].homeTeam.scores)
	})

	t.Run("games ErrNoGames returns empty schedule", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)

		scores, err := c.GetScoreboardForDate(date)
		require.NoError(t, err)
		assert.Empty(t, scores)
	})

	t.Run("nil empty results return empty schedule", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(nil, nil)

		scores, err := c.GetScoreboardForDate(date)
		require.NoError(t, err)
		assert.Empty(t, scores)
	})
}

func TestController_GetScoreboardForDateConcurrentCacheAccess(t *testing.T) {
	date := time.Date(2025, time.September, 10, 0, 0, 0, 0, time.UTC)
	controller := gomock.NewController(t)
	repo := repository.NewMockRepository(controller)
	repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).
		Return([]repository.Game{{ID: "g1", AwayTeam: "BUF", HomeTeam: "KC", GameClock: "Final", GameTime: date}}, nil).
		AnyTimes()

	c := &Controller{logger: zerolog.Nop(), repo: repo, cacheTTL: time.Minute}

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				scores, err := c.GetScoreboardForDate(date)
				if err != nil {
					errs <- err
					return
				}
				if len(scores) != 1 {
					errs <- errors.New("unexpected score count")
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("GetScoreboardForDate() error = %v", err)
	}
}
