package scoreboard

import (
	"sort"
	"time"
)

// League identifies the sport represented by a scoreboard.
type League string

const (
	LeagueMLB League = "mlb"
	LeagueNFL League = "nfl"
)

// Status is the normalized game status exposed by the JSON API.
type Status string

const (
	StatusPre       Status = "pre"
	StatusLive      Status = "live"
	StatusFinal     Status = "final"
	StatusDelayed   Status = "delayed"
	StatusPostponed Status = "postponed"
	StatusCanceled  Status = "canceled"
)

// Team is a team's abbreviation and current score.
type Team struct {
	Abbr  string `json:"abbr"`
	Score int    `json:"score"`
}

// Game is a single game on a scoreboard.
type Game struct {
	ID        string        `json:"id"`
	StartTime time.Time     `json:"startTime"`
	Away      Team          `json:"away"`
	Home      Team          `json:"home"`
	Status    Status        `json:"status"`
	Detail    string        `json:"detail"`
	Innings   *PeriodScores `json:"innings,omitempty"`
	Quarters  *PeriodScores `json:"quarters,omitempty"`
}

// PeriodScores is an optional per-period line score for a game (innings for
// MLB, quarters and overtime periods for NFL). Both slices are ordered by
// period and index 0 is the first period.
type PeriodScores struct {
	Away []int `json:"away"`
	Home []int `json:"home"`
}

// Board is the JSON response for a league/date scoreboard request.
type Board struct {
	Date   string `json:"date"`
	League League `json:"league"`
	Games  []Game `json:"games"`
}

// NewBoard builds a Board for the calendar date represented by date. Games is
// always non-nil so it marshals as a JSON array.
func NewBoard(date time.Time, league League, games []Game) Board {
	if games == nil {
		games = []Game{}
	}
	return Board{
		Date:   date.Format("2006-01-02"),
		League: league,
		Games:  games,
	}
}

// SortGames orders games by start time ascending, then by ID.
func SortGames(games []Game) {
	sort.Slice(games, func(i, j int) bool {
		if !games[i].StartTime.Equal(games[j].StartTime) {
			return games[i].StartTime.Before(games[j].StartTime)
		}
		return games[i].ID < games[j].ID
	})
}
