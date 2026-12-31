package rest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/nfl/logic/internal/data-access/db/repository"
	"github.com/rmarken5/mini-score/service/internal/scoreboard"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestController_ScoreboardFiltersEasternDayAndMapsGames(t *testing.T) {
	date := time.Date(2026, time.September, 10, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, time.September, 10, 12, 0, 0, 0, time.UTC)

	dayStart := time.Date(2026, time.September, 10, 4, 0, 0, 0, time.UTC)    // 00:00 EDT Sep 10
	dayEndIn := time.Date(2026, time.September, 11, 3, 59, 0, 0, time.UTC)   // 23:59 EDT Sep 10
	dayEndOut := time.Date(2026, time.September, 11, 4, 0, 0, 0, time.UTC)   // 00:00 EDT Sep 11
	otherDay := time.Date(2026, time.September, 12, 16, 0, 0, 0, time.UTC)   // Sat of same NFL week
	previousDay := time.Date(2026, time.September, 9, 23, 0, 0, 0, time.UTC) // Wed of same NFL week

	games := []repository.Game{
		{ID: "b", AwayTeam: "BUF", HomeTeam: "KC", Quarter: "4", GameClock: "05:43", GameTime: dayEndIn},
		{ID: "a", AwayTeam: "BAL", HomeTeam: "CIN", Quarter: "F", GameClock: "Final", GameTime: dayEndIn},
		{ID: "boundary-out", AwayTeam: "SF", HomeTeam: "DAL", Quarter: "", GameClock: "Fri, 12:00 AM", GameTime: dayEndOut},
		{ID: "other-day", AwayTeam: "NYG", HomeTeam: "PHI", Quarter: "", GameClock: "Sat, 12:00 PM", GameTime: otherDay},
		{ID: "previous-day", AwayTeam: "MIA", HomeTeam: "NE", Quarter: "", GameClock: "Wed, 7:00 PM", GameTime: previousDay},
		{ID: "start", AwayTeam: "NYJ", HomeTeam: "DEN", Quarter: "", GameClock: "Thu, 12:00 AM", GameTime: dayStart},
	}
	gts := []repository.GameTeamQuarterScore{
		{GameID: "b", TeamAbbreviation: "BUF", Score: "7"},
		{GameID: "b", TeamAbbreviation: "BUF", Score: "x"},
		{GameID: "b", TeamAbbreviation: "BUF", Score: "10"},
		{GameID: "b", TeamAbbreviation: "KC", Score: "3"},
		{GameID: "a", TeamAbbreviation: "BAL", Score: "14"},
		{GameID: "a", TeamAbbreviation: "BAL", Score: "7"},
		{GameID: "a", TeamAbbreviation: "CIN", Score: "21"},
		{GameID: "start", TeamAbbreviation: "NYJ", Score: "0"},
	}

	controller := gomock.NewController(t)
	repo := repository.NewMockRepository(controller)
	repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(gts, nil)
	repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(games, nil)
	c := &Controller{
		logger:   zerolog.Nop(),
		repo:     repo,
		cacheTTL: time.Minute,
		now:      func() time.Time { return now },
	}

	board, err := c.Scoreboard(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "2026-09-10", board.Date)
	assert.Equal(t, scoreboard.LeagueNFL, board.League)
	require.Len(t, board.Games, 3)
	assert.Equal(t, []string{"start", "a", "b"}, []string{board.Games[0].ID, board.Games[1].ID, board.Games[2].ID})

	startGame := board.Games[0]
	assert.Equal(t, time.UTC, startGame.StartTime.Location())
	assert.Equal(t, "NYJ", startGame.Away.Abbr)
	assert.Equal(t, "DEN", startGame.Home.Abbr)
	assert.Equal(t, scoreboard.StatusPre, startGame.Status)
	assert.Equal(t, "Thu, 12:00 AM", startGame.Detail)
	assert.Nil(t, startGame.Quarters, "pre-game NFL games must omit quarter scores")

	finalGame := board.Games[1]
	assert.Equal(t, "BAL", finalGame.Away.Abbr)
	assert.Equal(t, 21, finalGame.Away.Score)
	assert.Equal(t, "CIN", finalGame.Home.Abbr)
	assert.Equal(t, 21, finalGame.Home.Score)
	assert.Equal(t, scoreboard.StatusFinal, finalGame.Status)
	assert.Equal(t, "Final", finalGame.Detail)
	assert.Equal(t, &scoreboard.PeriodScores{Away: []int{14, 7}, Home: []int{21, 0}}, finalGame.Quarters)

	liveGame := board.Games[2]
	assert.Equal(t, "BUF", liveGame.Away.Abbr)
	assert.Equal(t, 17, liveGame.Away.Score)
	assert.Equal(t, 3, liveGame.Home.Score)
	assert.Equal(t, scoreboard.StatusLive, liveGame.Status)
	assert.Equal(t, "Q4 05:43", liveGame.Detail)
	assert.Equal(t, &scoreboard.PeriodScores{Away: []int{7, 0, 10}, Home: []int{3, 0, 0}}, liveGame.Quarters)

	second, err := c.Scoreboard(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, board, second, "second call should reuse the facade cache without another repo query")
}

func TestNFLScoreboardGameMapping(t *testing.T) {
	base := time.Date(2026, time.September, 10, 20, 0, 0, 0, time.UTC)

	testCases := []struct {
		name         string
		quarter      string
		clock        string
		startTime    time.Time
		away         []string
		home         []string
		wantAway     int
		wantHome     int
		wantState    scoreboard.Status
		wantDetail   string
		wantQuarters *scoreboard.PeriodScores
	}{
		{
			name: "final", quarter: "F", clock: "Final", startTime: base,
			away: []string{"7", "3", "x"}, home: []string{"14", "bad"},
			wantAway: 10, wantHome: 14, wantState: scoreboard.StatusFinal, wantDetail: "Final",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{7, 3, 0}, Home: []int{14, 0, 0}},
		},
		{
			name: "final four quarters", quarter: "F", clock: "Final", startTime: base,
			away: []string{"10", "6", "7", "13"}, home: []string{"7", "0", "3", "0"},
			wantAway: 36, wantHome: 10, wantState: scoreboard.StatusFinal, wantDetail: "Final",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{10, 6, 7, 13}, Home: []int{7, 0, 3, 0}},
		},
		{
			name: "overtime periods preserved", quarter: "F", clock: "Final", startTime: base,
			away: []string{"3", "7", "0", "10", "3", "0"}, home: []string{"0", "7", "3", "7", "3", "6"},
			wantAway: 23, wantHome: 26, wantState: scoreboard.StatusFinal, wantDetail: "Final",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{3, 7, 0, 10, 3, 0}, Home: []int{0, 7, 3, 7, 3, 6}},
		},
		{
			name: "final trimmed", quarter: " F ", clock: "Final", startTime: base,
			away: []string{"1"}, home: []string{"2"},
			wantAway: 1, wantHome: 2, wantState: scoreboard.StatusFinal, wantDetail: "Final",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{1}, Home: []int{2}},
		},
		{
			name: "live with clock", quarter: "4", clock: "05:43", startTime: base,
			away: []string{"7"}, home: []string{"10"},
			wantAway: 7, wantHome: 10, wantState: scoreboard.StatusLive, wantDetail: "Q4 05:43",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{7}, Home: []int{10}},
		},
		{
			name: "live Q2 four entries", quarter: "2", clock: "10:00", startTime: base,
			away: []string{"7", "3", "0", "0"}, home: []string{"0", "10", "0", "0"},
			wantAway: 10, wantHome: 10, wantState: scoreboard.StatusLive, wantDetail: "Q2 10:00",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{7, 3, 0, 0}, Home: []int{0, 10, 0, 0}},
		},
		{
			name: "live trimmed", quarter: " 2 ", clock: " 01:02 ", startTime: base,
			away: []string{"0"}, home: []string{"0"},
			wantAway: 0, wantHome: 0, wantState: scoreboard.StatusLive, wantDetail: "Q2 01:02",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{0}, Home: []int{0}},
		},
		{
			name: "live without clock", quarter: "1", clock: "   ", startTime: base,
			away: []string{"3"}, home: []string{"0"},
			wantAway: 3, wantHome: 0, wantState: scoreboard.StatusLive, wantDetail: "Q1",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{3}, Home: []int{0}},
		},
		{
			name: "invalid and empty score strings become zero", quarter: "F", clock: "Final", startTime: base,
			away: []string{"", "bad", "3"}, home: []string{"0", "x", ""},
			wantAway: 3, wantHome: 0, wantState: scoreboard.StatusFinal, wantDetail: "Final",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{0, 0, 3}, Home: []int{0, 0, 0}},
		},
		{
			name: "unequal slice lengths padded with zero", quarter: "F", clock: "Final", startTime: base,
			away: []string{"7"}, home: []string{"0", "3", "7", "10"},
			wantAway: 7, wantHome: 20, wantState: scoreboard.StatusFinal, wantDetail: "Final",
			wantQuarters: &scoreboard.PeriodScores{Away: []int{7, 0, 0, 0}, Home: []int{0, 3, 7, 10}},
		},
		{
			name: "pre with score rows omits quarters", quarter: "", clock: " Thu, 8:15 PM ", startTime: base,
			away: []string{"7", "3", "0", "0"}, home: []string{"0", "0", "0", "0"},
			wantAway: 10, wantHome: 0, wantState: scoreboard.StatusPre, wantDetail: "Thu, 8:15 PM",
		},
		{
			name: "live without score rows omits quarters", quarter: "1", clock: "15:00", startTime: base,
			away: []string{}, home: []string{},
			wantState: scoreboard.StatusLive, wantDetail: "Q1 15:00",
		},
		{
			name: "pre clock", quarter: "", clock: " Thu, 8:15 PM ", startTime: base,
			away: []string{}, home: []string{},
			wantState: scoreboard.StatusPre, wantDetail: "Thu, 8:15 PM",
		},
		{
			name: "pre start time fallback summer", quarter: "", clock: "", startTime: base,
			wantState: scoreboard.StatusPre, wantDetail: "Thu, 4:00 PM",
		},
		{
			name: "pre start time fallback winter", quarter: "", clock: "",
			startTime: time.Date(2026, time.January, 15, 1, 30, 0, 0, time.UTC),
			wantState: scoreboard.StatusPre, wantDetail: "Wed, 8:30 PM",
		},
		{
			name: "pre tbd", quarter: "", clock: "", startTime: time.Time{},
			wantState: scoreboard.StatusPre, wantDetail: "TBD",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			game := nflScoreboardGame(score{
				gameID:    "g1",
				awayTeam:  team{name: "BAL", scores: tc.away},
				homeTeam:  team{name: "CIN", scores: tc.home},
				quarter:   tc.quarter,
				gameClock: tc.clock,
				startTime: tc.startTime,
			})

			assert.Equal(t, "g1", game.ID)
			assert.True(t, game.StartTime.Equal(tc.startTime))
			assert.Equal(t, time.UTC, game.StartTime.Location())
			assert.Equal(t, "BAL", game.Away.Abbr)
			assert.Equal(t, tc.wantAway, game.Away.Score)
			assert.Equal(t, "CIN", game.Home.Abbr)
			assert.Equal(t, tc.wantHome, game.Home.Score)
			assert.Equal(t, tc.wantState, game.Status)
			assert.Equal(t, tc.wantDetail, game.Detail)
			assert.Equal(t, tc.wantQuarters, game.Quarters)
		})
	}
}

func TestNFLScoreboardGameQuartersJSONOmission(t *testing.T) {
	pre := nflScoreboardGame(score{
		gameID:    "g1",
		awayTeam:  team{name: "BAL", scores: []string{"7", "3", "0", "0"}},
		homeTeam:  team{name: "CIN", scores: []string{"0", "0", "0", "0"}},
		quarter:   "",
		gameClock: "1:00 PM",
	})
	data, err := json.Marshal(pre)
	require.NoError(t, err)
	assert.NotContains(t, string(data), `"quarters"`)
	assert.NotContains(t, string(data), `"innings"`)

	final := nflScoreboardGame(score{
		gameID:    "g2",
		awayTeam:  team{name: "BUF", scores: []string{"10", "6", "7", "13"}},
		homeTeam:  team{name: "BAL", scores: []string{"7", "0", "3", "0"}},
		quarter:   "F",
		gameClock: "Final",
	})
	data, err = json.Marshal(final)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"quarters":{"away":[10,6,7,13],"home":[7,0,3,0]}`)
	assert.NotContains(t, string(data), `"innings"`)
}

func TestController_ScoreboardEmptyAndErrors(t *testing.T) {
	date := time.Date(2026, time.September, 10, 0, 0, 0, 0, time.UTC)

	t.Run("empty schedule", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(nil, nil)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		board, err := c.Scoreboard(context.Background(), date)
		require.NoError(t, err)
		assert.Equal(t, "2026-09-10", board.Date)
		assert.Equal(t, scoreboard.LeagueNFL, board.League)
		require.NotNil(t, board.Games)
		assert.Empty(t, board.Games)
	})

	t.Run("no games error is empty schedule", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).Return(nil, repository.ErrNoGames)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		board, err := c.Scoreboard(context.Background(), date)
		require.NoError(t, err)
		require.NotNil(t, board.Games)
		assert.Empty(t, board.Games)
	})

	t.Run("quarter score repo error", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).
			Return(nil, errors.New("quarter score query failed"))
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		_, err := c.Scoreboard(context.Background(), date)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "quarter score query failed")
	})

	t.Run("games repo error", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		repo.EXPECT().GetGameTeamQuarterScore(gomock.Any(), gomock.Any()).Return(nil, nil)
		repo.EXPECT().GetGamesWithTeamAbv(gomock.Any(), gomock.Any()).
			Return(nil, errors.New("games query failed"))
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		_, err := c.Scoreboard(context.Background(), date)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "games query failed")
	})

	t.Run("canceled context returns early", func(t *testing.T) {
		controller := gomock.NewController(t)
		repo := repository.NewMockRepository(controller)
		c := &Controller{logger: zerolog.Nop(), repo: repo}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := c.Scoreboard(ctx, date)
		require.ErrorIs(t, err, context.Canceled)
	})
}
