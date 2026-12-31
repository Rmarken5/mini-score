package rest

import (
	"context"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/rmarken5/mini-score/service/internal/scoreboard"
)

var scoreboardEasternLocation = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*60*60)
	}
	return loc
}()

// Scoreboard returns the structured scoreboard for the Eastern calendar day of
// date. The underlying facade returns the whole Tuesday-Monday week, so games
// are filtered to the requested single day.
func (c *Controller) Scoreboard(ctx context.Context, date time.Time) (scoreboard.Board, error) {
	if err := ctx.Err(); err != nil {
		return scoreboard.Board{}, err
	}

	scores, err := c.GetScoreboardForDate(date)
	if err != nil {
		return scoreboard.Board{}, err
	}

	year, month, day := date.Date()
	start := time.Date(year, month, day, 0, 0, 0, 0, scoreboardEasternLocation)
	end := start.AddDate(0, 0, 1)

	games := make([]scoreboard.Game, 0, len(scores))
	for _, score := range scores {
		if score.startTime.Before(start) || !score.startTime.Before(end) {
			continue
		}
		games = append(games, nflScoreboardGame(score))
	}
	scoreboard.SortGames(games)
	return scoreboard.NewBoard(date, scoreboard.LeagueNFL, games), nil
}

func nflScoreboardGame(sc score) scoreboard.Game {
	quarter := strings.TrimSpace(sc.quarter)
	clock := strings.TrimSpace(sc.gameClock)

	status := scoreboard.StatusPre
	detail := ""
	switch {
	case quarter == "F":
		status = scoreboard.StatusFinal
		detail = "Final"
	case quarter != "":
		status = scoreboard.StatusLive
		detail = "Q" + quarter
		if clock != "" {
			detail += " " + clock
		}
	default:
		switch {
		case clock != "":
			detail = clock
		case !sc.startTime.IsZero():
			detail = sc.startTime.In(scoreboardEasternLocation).Format(gameTimeFormat)
		default:
			detail = "TBD"
		}
	}

	return scoreboard.Game{
		ID:        sc.gameID,
		StartTime: sc.startTime.UTC(),
		Away: scoreboard.Team{
			Abbr:  sc.awayTeam.name,
			Score: totalScore(sc.awayTeam.scores),
		},
		Home: scoreboard.Team{
			Abbr:  sc.homeTeam.name,
			Score: totalScore(sc.homeTeam.scores),
		},
		Status:   status,
		Detail:   detail,
		Quarters: nflQuarters(quarter, sc.awayTeam.scores, sc.homeTeam.scores),
	}
}

// nflQuarters converts per-period score strings into the JSON API shape. It is
// only present for games that have started or finished and have at least one
// quarter score row.
func nflQuarters(quarter string, awayScores, homeScores []string) *scoreboard.PeriodScores {
	if quarter == "" {
		return nil
	}
	periods := max(len(awayScores), len(homeScores))
	if periods == 0 {
		return nil
	}

	quarters := &scoreboard.PeriodScores{
		Away: make([]int, periods),
		Home: make([]int, periods),
	}
	for i, raw := range awayScores {
		if value, err := strconv.Atoi(raw); err == nil {
			quarters.Away[i] = value
		}
	}
	for i, raw := range homeScores {
		if value, err := strconv.Atoi(raw); err == nil {
			quarters.Home[i] = value
		}
	}
	return quarters
}
