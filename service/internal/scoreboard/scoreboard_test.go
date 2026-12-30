package scoreboard

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBoard(t *testing.T) {
	date := time.Date(2026, time.December, 30, 15, 4, 5, 0, time.UTC)

	board := NewBoard(date, LeagueMLB, nil)

	assert.Equal(t, "2026-12-30", board.Date)
	assert.Equal(t, LeagueMLB, board.League)
	require.NotNil(t, board.Games)
	assert.Empty(t, board.Games)

	emptyJSON, err := json.Marshal(board)
	require.NoError(t, err)
	assert.Equal(t, `{"date":"2026-12-30","league":"mlb","games":[]}`, string(emptyJSON))
}

func TestBoardJSONShapeAndFieldOrder(t *testing.T) {
	start := time.Date(2026, time.December, 31, 1, 15, 0, 0, time.UTC)
	board := NewBoard(
		time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC),
		LeagueNFL,
		[]Game{{
			ID:        "401772123",
			StartTime: start,
			Away:      Team{Abbr: "BAL", Score: 0},
			Home:      Team{Abbr: "CIN", Score: 0},
			Status:    StatusPre,
			Detail:    "Thu, 8:15 PM",
		}},
	)

	data, err := json.Marshal(board)
	require.NoError(t, err)
	want := `{"date":"2026-12-30","league":"nfl","games":[{"id":"401772123","startTime":"2026-12-31T01:15:00Z","away":{"abbr":"BAL","score":0},"home":{"abbr":"CIN","score":0},"status":"pre","detail":"Thu, 8:15 PM"}]}`
	assert.Equal(t, want, string(data))
}

func TestBoardJSONStatusEnumValues(t *testing.T) {
	statuses := map[Status]string{
		StatusPre:       "pre",
		StatusLive:      "live",
		StatusFinal:     "final",
		StatusDelayed:   "delayed",
		StatusPostponed: "postponed",
		StatusCanceled:  "canceled",
	}
	for status, want := range statuses {
		data, err := json.Marshal(status)
		require.NoError(t, err)
		assert.Equal(t, `"`+want+`"`, string(data))
	}
}

func TestSortGames(t *testing.T) {
	early := time.Date(2026, time.September, 10, 20, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	games := []Game{
		{ID: "b", StartTime: late},
		{ID: "z", StartTime: early},
		{ID: "a", StartTime: early},
	}

	SortGames(games)

	assert.Equal(t, []string{"a", "z", "b"}, []string{games[0].ID, games[1].ID, games[2].ID})
}
