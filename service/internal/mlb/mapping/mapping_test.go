package mapping

import (
	"testing"
	"time"

	"github.com/rmarken5/mini-score/service/internal/mlb/fetcher"
	"github.com/rmarken5/mini-score/service/internal/mlb/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testResponse() fetcher.FetchScoreResponse {
	return fetcher.FetchScoreResponse{
		GamePk: 744834,
		LiveData: fetcher.LiveData{
			Linescore: fetcher.Linescore{
				CurrentInning:        7,
				CurrentInningOrdinal: "7th",
				InningHalf:           "Bottom",
				Teams: fetcher.TeamStats{
					Away: fetcher.TeamStat{Runs: 3, Hits: 5, Errors: 1},
					Home: fetcher.TeamStat{Runs: 4, Hits: 8, Errors: 0},
				},
				Innings: fetcher.Innings{
					{Num: 1, Away: fetcher.Away{Runs: 1}, Home: fetcher.Home{Runs: 0}},
					{Num: 0, Away: fetcher.Away{Runs: 2}, Home: fetcher.Home{Runs: 4}},
				},
			},
		},
		GameData: fetcher.GameData{
			Status: fetcher.GameStatus{StatusCode: "I", DetailedState: "In Progress"},
			Teams: fetcher.Teams{
				Away: fetcher.TeamData{Abbreviation: "NYM"},
				Home: fetcher.TeamData{Abbreviation: "WSH"},
			},
			DateTime: fetcher.DateTime{DateTime: time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)},
		},
	}
}

func TestMapGame_Valid(t *testing.T) {
	game, innings, ok := MapGame(testResponse())
	require.True(t, ok)
	assert.Equal(t, "744834", game.ID)
	assert.True(t, game.GameTime.Equal(time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC)))
	assert.Equal(t, "I", game.StatusCode)
	assert.Equal(t, "In Progress", game.DetailedState)
	assert.Equal(t, "NYM", game.AwayTeam)
	assert.Equal(t, "WSH", game.HomeTeam)
	assert.Equal(t, 3, game.AwayScore)
	assert.Equal(t, 4, game.HomeScore)
	assert.Equal(t, 5, game.AwayHits)
	assert.Equal(t, 8, game.HomeHits)
	assert.Equal(t, 1, game.AwayErrors)
	assert.Equal(t, 0, game.HomeErrors)
	assert.Equal(t, 7, game.CurrentInning)
	assert.Equal(t, "7th", game.CurrentInningOrdinal)
	assert.Equal(t, "Bottom", game.InningHalf)

	require.Len(t, innings, 4)
	// The second inning had Num 0 and falls back to its 1-based index.
	assert.Equal(t, []repository.InningScore{
		{GameID: "744834", Half: "away", Inning: 1, Runs: 1},
		{GameID: "744834", Half: "home", Inning: 1, Runs: 0},
		{GameID: "744834", Half: "away", Inning: 2, Runs: 2},
		{GameID: "744834", Half: "home", Inning: 2, Runs: 4},
	}, innings)
}

func TestMapGame_RejectsIncompleteResponses(t *testing.T) {
	t.Run("missing gamePk", func(t *testing.T) {
		resp := testResponse()
		resp.GamePk = 0
		_, _, ok := MapGame(resp)
		assert.False(t, ok)
	})
	t.Run("missing away team", func(t *testing.T) {
		resp := testResponse()
		resp.GameData.Teams.Away.Abbreviation = "  "
		_, _, ok := MapGame(resp)
		assert.False(t, ok)
	})
	t.Run("missing home team", func(t *testing.T) {
		resp := testResponse()
		resp.GameData.Teams.Home.Abbreviation = ""
		_, _, ok := MapGame(resp)
		assert.False(t, ok)
	})
	t.Run("missing game time", func(t *testing.T) {
		resp := testResponse()
		resp.GameData.DateTime.DateTime = time.Time{}
		_, _, ok := MapGame(resp)
		assert.False(t, ok)
	})
}

func TestMapGame_NoInnings(t *testing.T) {
	resp := testResponse()
	resp.LiveData.Linescore.Innings = nil
	game, innings, ok := MapGame(resp)
	require.True(t, ok)
	assert.Equal(t, "744834", game.ID)
	assert.Empty(t, innings)
}

func TestFingerprint_ChangesWhenGameOrInningsChange(t *testing.T) {
	game := repository.Game{
		ID: "744834", GameTime: time.Date(2024, time.July, 4, 17, 5, 0, 0, time.UTC),
		StatusCode: "I", DetailedState: "In Progress", AwayTeam: "NYM", HomeTeam: "WSH",
		AwayScore: 3, HomeScore: 4, AwayHits: 5, HomeHits: 8, AwayErrors: 1, HomeErrors: 0,
		CurrentInning: 7, CurrentInningOrdinal: "7th", InningHalf: "Bottom",
	}
	innings := []repository.InningScore{
		{GameID: "744834", Half: "away", Inning: 1, Runs: 1},
		{GameID: "744834", Half: "home", Inning: 1, Runs: 0},
	}

	base := Fingerprint(game, innings)
	assert.Equal(t, base, Fingerprint(game, innings), "fingerprint must be stable")

	changedGame := game
	changedGame.AwayScore = 5
	assert.NotEqual(t, base, Fingerprint(changedGame, innings), "score change must change fingerprint")

	changedInnings := []repository.InningScore{
		{GameID: "744834", Half: "away", Inning: 1, Runs: 1},
		{GameID: "744834", Half: "home", Inning: 1, Runs: 2},
	}
	assert.NotEqual(t, base, Fingerprint(game, changedInnings), "inning change must change fingerprint")

	changedTime := game
	changedTime.GameTime = game.GameTime.Add(time.Minute)
	assert.NotEqual(t, base, Fingerprint(changedTime, innings), "game time change must change fingerprint")
}
