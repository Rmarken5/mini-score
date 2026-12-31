package facade

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/rmarken5/mini-score/service/internal/scoreboard"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sampleFetchScore() *fetcher.FetchScoreResponse {
	return &fetcher.FetchScoreResponse{
		GamePk: 745123,
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        7,
				CurrentInningOrdinal: "7th",
				InningHalf:           "Top",
				Teams: fetcher.TeamStats{
					Away: fetcher.TeamStat{Runs: 2},
					Home: fetcher.TeamStat{Runs: 3},
				},
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{StatusCode: "I", DetailedState: "In Progress"},
			Teams: fetcher.Teams{
				Away: fetcher.TeamData{Abbreviation: "BOS", TeamName: "Red Sox"},
				Home: fetcher.TeamData{Abbreviation: "NYY", TeamName: "Yankees"},
			},
			DateTime: fetcher.DateTime{
				DateTime: time.Date(2026, time.January, 15, 20, 5, 0, 0, time.UTC),
				Time:     "7:05",
				AMPM:     "PM",
			},
		},
	}
}

func TestClassifyMLBStatus(t *testing.T) {
	testCases := []struct {
		name     string
		code     string
		detailed string
		want     scoreboard.Status
	}{
		{name: "code I live", code: "I", want: scoreboard.StatusLive},
		{name: "code F final", code: "F", want: scoreboard.StatusFinal},
		{name: "code O final", code: "O", want: scoreboard.StatusFinal},
		{name: "code D delayed", code: "D", want: scoreboard.StatusDelayed},
		{name: "code T postponed", code: "T", want: scoreboard.StatusPostponed},
		{name: "code C completed final", code: "C", detailed: "Completed Early", want: scoreboard.StatusFinal},
		{name: "code C canceled", code: "C", detailed: "Cancelled", want: scoreboard.StatusCanceled},
		{name: "code C no detail canceled", code: "C", want: scoreboard.StatusCanceled},
		{name: "code P pre", code: "P", want: scoreboard.StatusPre},
		{name: "code S pre", code: "S", want: scoreboard.StatusPre},
		{name: "code normalized", code: " i ", want: scoreboard.StatusLive},
		{name: "detailed delayed", detailed: "Delayed", want: scoreboard.StatusDelayed},
		{name: "detailed delayed start", detailed: "Delayed Start", want: scoreboard.StatusDelayed},
		{name: "detailed suspended", detailed: "Suspended", want: scoreboard.StatusDelayed},
		{name: "detailed postponed", detailed: "Postponed", want: scoreboard.StatusPostponed},
		{name: "detailed cancelled", detailed: "Cancelled", want: scoreboard.StatusCanceled},
		{name: "detailed final", detailed: "Final", want: scoreboard.StatusFinal},
		{name: "detailed game over", detailed: "Game Over", want: scoreboard.StatusFinal},
		{name: "detailed completed", detailed: "Completed", want: scoreboard.StatusFinal},
		{name: "detailed in progress", detailed: "In Progress", want: scoreboard.StatusLive},
		{name: "detailed unknown defaults pre", detailed: "Scheduled", want: scoreboard.StatusPre},
		{name: "empty defaults pre", want: scoreboard.StatusPre},
		{name: "unknown code falls back to detailed", code: "X", detailed: "In Progress", want: scoreboard.StatusLive},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			score := sampleFetchScore()
			score.GameData.Status.StatusCode = tc.code
			score.GameData.Status.DetailedState = tc.detailed
			assert.Equal(t, tc.want, classifyMLBStatus(score))
		})
	}
}

func TestMLBScoreboardDetail_FixedStatuses(t *testing.T) {
	testCases := []struct {
		status scoreboard.Status
		want   string
	}{
		{status: scoreboard.StatusFinal, want: "Final"},
		{status: scoreboard.StatusDelayed, want: "Delayed"},
		{status: scoreboard.StatusPostponed, want: "Postponed"},
		{status: scoreboard.StatusCanceled, want: "Canceled"},
	}
	for _, tc := range testCases {
		t.Run(tc.want, func(t *testing.T) {
			assert.Equal(t, tc.want, mlbScoreboardDetail(sampleFetchScore(), tc.status))
		})
	}
}

func TestMLBScoreboardDetail_Live(t *testing.T) {
	testCases := []struct {
		name          string
		half          string
		ordinal       string
		currentInning int
		want          string
	}{
		{name: "top", half: "Top", ordinal: "7th", want: "Top 7th"},
		{name: "bottom normalized", half: "bottom", ordinal: "7th", want: "Bot 7th"},
		{name: "bot normalized", half: "BOT", ordinal: "3rd", want: "Bot 3rd"},
		{name: "middle normalized", half: "middle", ordinal: "5th", want: "Mid 5th"},
		{name: "mid normalized", half: " mid ", ordinal: "5th", want: "Mid 5th"},
		{name: "end normalized", half: " end ", ordinal: "8th", want: "End 8th"},
		{name: "trimmed default", half: "  Extra  ", ordinal: "1st", want: "Extra 1st"},
		{name: "ordinal from current inning", half: "Top", currentInning: 7, want: "Top 7"},
		{name: "missing half", half: "", ordinal: "7th", want: "Live"},
		{name: "blank half", half: "   ", ordinal: "7th", want: "Live"},
		{name: "missing ordinal", half: "Top", ordinal: "", currentInning: 0, want: "Live"},
		{name: "trims ordinal then missing", half: "Top", ordinal: "   ", currentInning: -1, want: "Live"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			score := sampleFetchScore()
			score.LiveData.Linescore.InningHalf = tc.half
			score.LiveData.Linescore.CurrentInningOrdinal = tc.ordinal
			score.LiveData.Linescore.CurrentInning = tc.currentInning
			assert.Equal(t, tc.want, mlbScoreboardDetail(score, scoreboard.StatusLive))
		})
	}
}

func TestMLBScoreboardDetail_Pre(t *testing.T) {
	testCases := []struct {
		name     string
		timeStr  string
		ampm     string
		dateTime time.Time
		want     string
	}{
		{
			name: "time and ampm", timeStr: "7:05", ampm: "PM",
			want: "7:05 PM",
		},
		{
			name: "trimmed time and ampm", timeStr: " 1:05 ", ampm: " AM ",
			want: "1:05 AM",
		},
		{
			name: "eastern winter from datetime", dateTime: time.Date(2026, time.January, 15, 20, 0, 0, 0, time.UTC),
			want: "3:00 PM",
		},
		{
			name: "eastern summer from datetime", timeStr: "7:05",
			dateTime: time.Date(2026, time.July, 4, 17, 5, 0, 0, time.UTC),
			want:     "1:05 PM",
		},
		{
			name: "time only when datetime zero", timeStr: " 7:05 ",
			want: "7:05",
		},
		{
			name: "tbd when empty",
			want: "TBD",
		},
		{
			name: "tbd when whitespace", timeStr: "   ",
			want: "TBD",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			score := sampleFetchScore()
			score.GameData.DateTime.Time = tc.timeStr
			score.GameData.DateTime.AMPM = tc.ampm
			score.GameData.DateTime.DateTime = tc.dateTime
			assert.Equal(t, tc.want, mlbScoreboardDetail(score, scoreboard.StatusPre))
		})
	}
}

func TestScoreboardGameFromFetch_MapsFields(t *testing.T) {
	eastern := time.FixedZone("EST", -5*60*60)
	score := sampleFetchScore()
	score.GamePk = 745123
	score.GameData.DateTime.DateTime = time.Date(2026, time.January, 15, 15, 0, 0, 0, eastern)
	score.GameData.Teams.Away = fetcher.TeamData{Abbreviation: "", TeamName: "Red Sox"}
	score.GameData.Teams.Home = fetcher.TeamData{Abbreviation: "NYY", TeamName: "Yankees"}
	score.LiveData.Linescore.Teams.Away.Runs = 2
	score.LiveData.Linescore.Teams.Home.Runs = 3

	game := scoreboardGameFromFetch(score)

	assert.Equal(t, "745123", game.ID)
	assert.Equal(t, time.Date(2026, time.January, 15, 20, 0, 0, 0, time.UTC), game.StartTime)
	assert.Equal(t, time.UTC, game.StartTime.Location())
	assert.Equal(t, scoreboard.Team{Abbr: "Red Sox", Score: 2}, game.Away)
	assert.Equal(t, scoreboard.Team{Abbr: "NYY", Score: 3}, game.Home)
	assert.Equal(t, scoreboard.StatusLive, game.Status)
	assert.Equal(t, "Top 7th", game.Detail)
}

func TestScoreboardGamesFromFetch_SortsAndSkipsNil(t *testing.T) {
	base := time.Date(2026, time.June, 15, 17, 0, 0, 0, time.UTC)

	makeGame := func(pk int, start time.Time) *fetcher.FetchScoreResponse {
		score := sampleFetchScore()
		score.GamePk = pk
		score.GameData.DateTime.DateTime = start
		return score
	}

	games := scoreboardGamesFromFetch([]*fetcher.FetchScoreResponse{
		nil,
		makeGame(2, base),
		makeGame(1, base),
		makeGame(9, base.Add(-time.Hour)),
	})

	require.Len(t, games, 3)
	assert.Equal(t, []string{"9", "1", "2"}, []string{games[0].ID, games[1].ID, games[2].ID})
}

func TestScoreFacadeImpl_ScoreboardFromDatabase(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	reader := &fakeReader{
		games: []repository.Game{
			testGame("20", "LAD", "SF", "F", "Final", time.Date(2024, time.July, 4, 23, 0, 0, 0, time.UTC), 3, 2),
			testGame("10", "NYM", "WSH", "I", "In Progress", time.Date(2024, time.July, 4, 17, 0, 0, 0, time.UTC), 1, 0),
		},
	}
	facade := newScoreFacadeWithReader(zerolog.Nop(), reader)

	board, err := facade.Scoreboard(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "2024-07-04", board.Date)
	assert.Equal(t, scoreboard.LeagueMLB, board.League)
	require.Len(t, board.Games, 2)

	assert.Equal(t, "10", board.Games[0].ID)
	assert.Equal(t, time.Date(2024, time.July, 4, 17, 0, 0, 0, time.UTC), board.Games[0].StartTime)
	assert.Equal(t, "NYM", board.Games[0].Away.Abbr)
	assert.Equal(t, 1, board.Games[0].Away.Score)
	assert.Equal(t, "WSH", board.Games[0].Home.Abbr)
	assert.Equal(t, 0, board.Games[0].Home.Score)
	assert.Equal(t, scoreboard.StatusLive, board.Games[0].Status)
	assert.Equal(t, "Top 9th", board.Games[0].Detail)

	assert.Equal(t, "20", board.Games[1].ID)
	assert.Equal(t, scoreboard.StatusFinal, board.Games[1].Status)
	assert.Equal(t, "Final", board.Games[1].Detail)
	assert.Equal(t, 3, board.Games[1].Away.Score)
	assert.Equal(t, 2, board.Games[1].Home.Score)

	assert.True(t, reader.gotStart.Equal(time.Date(2024, time.July, 4, 4, 0, 0, 0, time.UTC)), "got start %s", reader.gotStart)
	assert.True(t, reader.gotEnd.Equal(time.Date(2024, time.July, 5, 4, 0, 0, 0, time.UTC)), "got end %s", reader.gotEnd)
}

func TestScoreFacadeImpl_ScoreboardEmpty(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)
	facade := newScoreFacadeWithReader(zerolog.Nop(), &fakeReader{})

	board, err := facade.Scoreboard(context.Background(), date)
	require.NoError(t, err)
	assert.Equal(t, "2024-07-04", board.Date)
	assert.Equal(t, scoreboard.LeagueMLB, board.League)
	require.NotNil(t, board.Games)
	assert.Empty(t, board.Games)
}

func TestScoreFacadeImpl_ScoreboardErrors(t *testing.T) {
	date := time.Date(2024, time.July, 4, 0, 0, 0, 0, time.UTC)

	t.Run("list games", func(t *testing.T) {
		sentinel := errors.New("db down")
		facade := newScoreFacadeWithReader(zerolog.Nop(), &fakeReader{listGamesErr: sentinel})
		_, err := facade.Scoreboard(context.Background(), date)
		require.ErrorIs(t, err, sentinel)
	})

	t.Run("list innings", func(t *testing.T) {
		sentinel := errors.New("innings down")
		reader := &fakeReader{
			games:          []repository.Game{testGame("1", "NYM", "WSH", "F", "Final", date, 0, 1)},
			listInningsErr: sentinel,
		}
		facade := newScoreFacadeWithReader(zerolog.Nop(), reader)
		_, err := facade.Scoreboard(context.Background(), date)
		require.ErrorIs(t, err, sentinel)
	})
}

func TestScoreFacadeImpl_ScoreboardFallback(t *testing.T) {
	date := time.Date(2024, time.June, 15, 0, 0, 0, 0, time.UTC)
	gameTime := time.Date(2024, time.June, 15, 17, 5, 0, 0, time.UTC)

	t.Run("uses fallback and persists games", func(t *testing.T) {
		response := fallbackResponse(777, "BOS", "NYY", "F", "Final", gameTime, 2, 3)
		upstream := &fakeFallbackFetcher{responses: []fetcher.FetchScoreResponse{response}}
		writer := &fakeWriter{}
		facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, writer, upstream)

		board, err := facade.Scoreboard(context.Background(), date)
		require.NoError(t, err)
		assert.Equal(t, "2024-06-15", board.Date)
		assert.Equal(t, scoreboard.LeagueMLB, board.League)
		require.Len(t, board.Games, 1)
		assert.Equal(t, "777", board.Games[0].ID)
		assert.Equal(t, "BOS", board.Games[0].Away.Abbr)
		assert.Equal(t, "NYY", board.Games[0].Home.Abbr)
		assert.Equal(t, 2, board.Games[0].Away.Score)
		assert.Equal(t, 3, board.Games[0].Home.Score)
		assert.Equal(t, scoreboard.StatusFinal, board.Games[0].Status)
		assert.Equal(t, 1, upstream.callCount())
		require.Equal(t, 1, writer.calls)

		_, err = facade.Scoreboard(context.Background(), date)
		require.NoError(t, err)
		assert.Equal(t, 1, upstream.callCount(), "second request should reuse fallback cache")
	})

	t.Run("abbreviation fallback in fallback response", func(t *testing.T) {
		response := fallbackResponse(778, "BOS", "NYY", "F", "Final", gameTime, 1, 0)
		response.GameData.Teams.Away.Abbreviation = ""
		response.GameData.Teams.Away.TeamName = "Red Sox"
		upstream := &fakeFallbackFetcher{responses: []fetcher.FetchScoreResponse{response}}
		facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, &fakeWriter{}, upstream)

		board, err := facade.Scoreboard(context.Background(), date)
		require.NoError(t, err)
		require.Len(t, board.Games, 1)
		assert.Equal(t, "Red Sox", board.Games[0].Away.Abbr)
		assert.Equal(t, "NYY", board.Games[0].Home.Abbr)
		assert.Equal(t, 1, upstream.callCount())
	})

	t.Run("fallback failure returns empty board", func(t *testing.T) {
		upstream := &fakeFallbackFetcher{err: errors.New("mlb api unavailable")}
		facade := newScoreFacadeWithFallback(zerolog.Nop(), &fakeReader{}, &fakeWriter{}, upstream)

		board, err := facade.Scoreboard(context.Background(), date)
		require.NoError(t, err)
		require.NotNil(t, board.Games)
		assert.Empty(t, board.Games)
	})
}

func linescoreInning(num, awayRuns, homeRuns int) fetcher.Inning {
	return fetcher.Inning{
		Num:  num,
		Away: fetcher.Away{Runs: awayRuns},
		Home: fetcher.Home{Runs: homeRuns},
	}
}

func inningsForScore(score *fetcher.FetchScoreResponse) *scoreboard.PeriodScores {
	return scoreboardGameFromFetch(score).Innings
}

func TestScoreboardGameFromFetch_InningsNineInnings(t *testing.T) {
	score := sampleFetchScore()
	var innings fetcher.Innings
	for i := 1; i <= 9; i++ {
		innings = append(innings, linescoreInning(i, i%3, (i+1)%4))
	}
	score.LiveData.Linescore.Innings = innings

	got := inningsForScore(score)
	require.NotNil(t, got)
	assert.Equal(t, []int{1, 2, 0, 1, 2, 0, 1, 2, 0}, got.Away)
	assert.Equal(t, []int{2, 3, 0, 1, 2, 3, 0, 1, 2}, got.Home)
}

func TestScoreboardGameFromFetch_InningsExtraInnings(t *testing.T) {
	score := sampleFetchScore()
	var innings fetcher.Innings
	for i := 1; i <= 12; i++ {
		innings = append(innings, linescoreInning(i, i, i+1))
	}
	score.LiveData.Linescore.Innings = innings

	got := inningsForScore(score)
	require.NotNil(t, got)
	require.Len(t, got.Away, 12)
	require.Len(t, got.Home, 12)
	assert.Equal(t, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, got.Away)
	assert.Equal(t, []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}, got.Home)
}

func TestScoreboardGameFromFetch_InningsShortGame(t *testing.T) {
	score := sampleFetchScore()
	score.LiveData.Linescore.Innings = fetcher.Innings{
		linescoreInning(1, 1, 0),
		linescoreInning(2, 0, 2),
		linescoreInning(3, 3, 0),
		linescoreInning(4, 0, 1),
		linescoreInning(5, 2, 0),
	}

	got := inningsForScore(score)
	require.NotNil(t, got)
	assert.Equal(t, []int{1, 0, 3, 0, 2}, got.Away)
	assert.Equal(t, []int{0, 2, 0, 1, 0}, got.Home)
}

func TestScoreboardGameFromFetch_InningsUnorderedDuplicatesAndInvalidNumbers(t *testing.T) {
	score := sampleFetchScore()
	score.LiveData.Linescore.Innings = fetcher.Innings{
		linescoreInning(3, 3, 30),
		linescoreInning(0, 9, 9),
		linescoreInning(1, 1, 10),
		linescoreInning(2, 2, 20),
		linescoreInning(2, 4, 40), // duplicate: last valid wins
		linescoreInning(-1, 8, 80),
	}

	got := inningsForScore(score)
	require.NotNil(t, got)
	assert.Equal(t, []int{1, 4, 3}, got.Away)
	assert.Equal(t, []int{10, 40, 30}, got.Home)
}

func TestScoreboardGameFromFetch_InningsAllZeroRowsIncluded(t *testing.T) {
	score := sampleFetchScore()
	var innings fetcher.Innings
	for i := 1; i <= 9; i++ {
		innings = append(innings, linescoreInning(i, 0, 0))
	}
	score.LiveData.Linescore.Innings = innings

	got := inningsForScore(score)
	require.NotNil(t, got)
	assert.Equal(t, make([]int, 9), got.Away)
	assert.Equal(t, make([]int, 9), got.Home)
}

func TestScoreboardGameFromFetch_InningsEmptyOrNonPositiveIsNil(t *testing.T) {
	for _, tc := range []struct {
		name    string
		innings fetcher.Innings
	}{
		{name: "nil"},
		{name: "empty", innings: fetcher.Innings{}},
		{name: "non-positive numbers", innings: fetcher.Innings{
			linescoreInning(0, 1, 2),
			linescoreInning(-2, 3, 4),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			score := sampleFetchScore()
			score.LiveData.Linescore.Innings = tc.innings
			assert.Nil(t, inningsForScore(score))
		})
	}
}

func TestScoreboardGameFromFetch_InningsFromDatabaseReader(t *testing.T) {
	date := time.Date(2026, time.June, 15, 0, 0, 0, 0, time.UTC)
	reader := &fakeReader{
		games: []repository.Game{
			testGame("823452", "MIA", "PHI", "F", "Final", time.Date(2026, time.June, 15, 22, 40, 0, 0, time.UTC), 0, 7),
		},
		innings: []repository.InningScore{
			{GameID: "823452", Half: "home", Inning: 2, Runs: 1},
			{GameID: "823452", Half: "away", Inning: 1, Runs: 0},
			{GameID: "823452", Half: "home", Inning: 1, Runs: 0},
		},
	}
	facade := newScoreFacadeWithReader(zerolog.Nop(), reader)

	board, err := facade.Scoreboard(context.Background(), date)
	require.NoError(t, err)
	require.Len(t, board.Games, 1)
	require.NotNil(t, board.Games[0].Innings)
	assert.Equal(t, []int{0, 0}, board.Games[0].Innings.Away)
	assert.Equal(t, []int{0, 1}, board.Games[0].Innings.Home)
}
